package server

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"sync"
	"time"
)

const historySlot = 15_000 // milliseconds
const historyGap = 90_000

func (s *Server) setSystemMonitor(c *ctx) (any, error) {
	var req struct{ Enabled *bool }
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	if req.Enabled == nil {
		return nil, badRequest("enabled is required")
	}
	q := "DELETE FROM system_monitors WHERE owner_id=?"
	if *req.Enabled {
		q = "INSERT OR IGNORE INTO system_monitors(owner_id) VALUES(?)"
	}
	if _, err := s.db.W.Exec(q, c.a.ID); err != nil {
		return nil, err
	}
	return obj{"enabled": *req.Enabled}, nil
}

func usedPct(total, available uint64) *float64 {
	if total == 0 {
		return nil
	}
	v := math.Round((1-float64(available)/float64(total))*1000) / 10
	return &v
}

// Only store graph values. The database supplies the host and checks the
// opt-in and ownership again at write time, including for late replies.
func (s *Server) saveSystemPoint(h monitorHost, id string, at int64, m systemSample) error {
	if m.CPUPct == nil && m.MemTotal == 0 && m.DiskTotal == 0 {
		return nil
	}
	_, err := s.db.W.Exec(`INSERT INTO system_history(owner_id,host,slot,agent_id,sampled_at,cpu,memory,disk,disk_total)
 SELECT a.owner_id,COALESCE(NULLIF(a.runtime_host,''),'@'||a.id),?,a.id,?,?,?,?,?
 FROM principals a JOIN system_monitors o ON o.owner_id=a.owner_id
 WHERE a.owner_id=? AND a.id=? AND COALESCE(a.runtime_host,'')=? AND a.kind='agent' AND a.disabled=0 AND a.deleted_at IS NULL
 ON CONFLICT(owner_id,host,slot,agent_id) DO UPDATE SET sampled_at=excluded.sampled_at,
 cpu=excluded.cpu,memory=excluded.memory,disk=excluded.disk,disk_total=excluded.disk_total
 WHERE excluded.sampled_at>sampled_at`, at/historySlot, at, m.CPUPct, usedPct(m.MemTotal, m.MemAvailable), usedPct(m.DiskTotal, m.DiskAvailable), float64(m.DiskTotal), h.owner, id, h.host)
	return err
}

type metricStats struct {
	Min float64 `json:"min"`
	Sum float64 `json:"sum"`
	N   int     `json:"n"`
}

type historyStats struct {
	CPU    *metricStats `json:"cpu,omitempty"`
	Memory *metricStats `json:"memory,omitempty"`
	Disk   *metricStats `json:"disk,omitempty"`
}

func addMetric(stats **metricStats, value *float64) {
	if value == nil {
		return
	}
	if *stats == nil {
		*stats = &metricStats{Min: *value}
	}
	s := *stats
	s.Min = min(s.Min, *value)
	s.Sum += *value
	s.N++
}

func (s *historyStats) add(p historyPoint) {
	addMetric(&s.CPU, p.CPU)
	addMetric(&s.Memory, p.Memory)
	addMetric(&s.Disk, p.Disk)
}

type historyPoint struct {
	Stats     *historyStats `json:"stats,omitempty"`
	At        int64         `json:"at"`
	From      int64         `json:"from,omitempty"`
	Source    string        `json:"source"`
	CPU       *float64      `json:"cpu,omitempty"`
	Memory    *float64      `json:"memory,omitempty"`
	Disk      *float64      `json:"disk,omitempty"`
	DiskTotal float64       `json:"diskTotal,omitempty"`
}

func peak(a, b *float64) *float64 {
	if a == nil || (b != nil && *b > *a) {
		return b
	}
	return a
}

// Consume newest first. Preserve the original peak fields for older clients.
// Counts are per metric because a reading can omit individual measurements.
func appendHistory(points []historyPoint, p historyPoint, step int64) []historyPoint {
	if step > 0 && len(points) > 0 {
		last := &points[len(points)-1]
		if last.At/step == p.At/step && last.Source == p.Source && last.DiskTotal == p.DiskTotal && last.From-p.At <= historyGap {
			last.From = p.At
			last.Stats.add(p)
			last.CPU = peak(last.CPU, p.CPU)
			last.Memory = peak(last.Memory, p.Memory)
			last.Disk = peak(last.Disk, p.Disk)
			return points
		}
	}
	if step > 0 {
		p.From = p.At
		p.Stats = &historyStats{}
		p.Stats.add(p)
	}
	return append(points, p)
}

func (s *Server) systemHistory(c *ctx) (any, error) {
	id := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, id); err != nil {
		return nil, err
	}
	var host string
	var enabled bool
	if err := s.db.R.QueryRow(`SELECT COALESCE(NULLIF(runtime_host,''),'@'||id),
 EXISTS(SELECT 1 FROM system_monitors WHERE owner_id=?) FROM principals WHERE id=? AND owner_id=?`, c.a.ID, id, c.a.ID).Scan(&host, &enabled); err != nil {
		return nil, err
	}
	return s.hostHistory(c.r.Context(), c.a.ID, host, c.r.URL.Query().Get("range"), enabled, now())
}

func (s *Server) hostHistory(ctx context.Context, owner, host, window string, enabled bool, at int64) (obj, error) {
	var period, step time.Duration
	switch window {
	case "5m":
		period = 5 * time.Minute
	case "", "1h":
		period = time.Hour
	case "24h":
		period, step = 24*time.Hour, 5*time.Minute
	case "7d":
		period, step = 7*24*time.Hour, 30*time.Minute
	default:
		return nil, badRequest("invalid history range")
	}
	since := at - period.Milliseconds()
	// Keep the first few hours useful even if the user chose the week view.
	if step > 0 {
		var oldest int64
		err := s.db.R.QueryRowContext(ctx, `SELECT sampled_at FROM system_history
 WHERE owner_id=? AND host=? AND slot>=? AND sampled_at>=? ORDER BY slot LIMIT 1`,
			owner, host, since/historySlot, since).Scan(&oldest)
		switch {
		case err != nil && err != sql.ErrNoRows:
			return nil, err
		case err == sql.ErrNoRows || at-oldest <= time.Hour.Milliseconds():
			step = 0
		case at-oldest <= (24 * time.Hour).Milliseconds():
			step = 5 * time.Minute
		}
	}
	rows, err := s.db.R.QueryContext(ctx, `SELECT sampled_at,agent_id,cpu,memory,disk,disk_total FROM system_history
 WHERE owner_id=? AND host=? AND slot>=? AND sampled_at BETWEEN ? AND ?
 ORDER BY slot DESC,sampled_at DESC`, owner, host, since/historySlot, since, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := make([]historyPoint, 0, 360)
	truncated := false
	for rows.Next() {
		var p historyPoint
		if err := rows.Scan(&p.At, &p.Source, &p.CPU, &p.Memory, &p.Disk, &p.DiskTotal); err != nil {
			return nil, err
		}
		points = appendHistory(points, p, step.Milliseconds())
		if len(points) > 1000 {
			points = points[:1000]
			truncated = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(points)
	return obj{"points": points, "now": at, "stepMs": step.Milliseconds(), "enabled": enabled, "truncated": truncated}, nil
}

type monitorHost struct{ owner, host string }
type monitorTarget struct {
	monitorHost
	ids []string
}

// Both callers use the same ordering. A foreground request can address any
// member of the host, including an offline one. The scheduler only visits
// accounts that opted in.
func (s *Server) monitorTargets(ctx context.Context, only *monitorHost) ([]monitorTarget, error) {
	q := `SELECT a.owner_id,a.runtime_host,a.id FROM principals a
 WHERE a.kind='agent' AND a.deleted_at IS NULL AND a.disabled=0 AND a.runtime_host<>''`
	var args []any
	if only == nil {
		q += ` AND a.owner_id IN (SELECT m.owner_id FROM system_monitors m
 JOIN principals u ON u.id=m.owner_id AND u.disabled=0 AND u.deleted_at IS NULL)`
	} else {
		q += " AND a.owner_id=? AND a.runtime_host=?"
		args = []any{only.owner, only.host}
	}
	rows, err := s.db.R.QueryContext(ctx, q+" ORDER BY a.owner_id,a.runtime_host,a.created_at,a.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []monitorTarget
	for rows.Next() {
		var h monitorHost
		var id string
		if err := rows.Scan(&h.owner, &h.host, &id); err != nil {
			return nil, err
		}
		if !s.hub.online(id) {
			continue
		}
		if len(targets) == 0 || targets[len(targets)-1].monitorHost != h {
			targets = append(targets, monitorTarget{monitorHost: h})
		}
		t := &targets[len(targets)-1]
		t.ids = append(t.ids, id)
	}
	return targets, rows.Err()
}

type hostReading struct {
	source, status string
	at             int64
	sample         systemSample
}

// The result is immutable once done is closed. Only host data is shared.
// Agent summaries are read separately for the caller's selected row.
type hostCheck struct {
	done   chan struct{}
	result hostReading
}

func (s *Server) readHost(ctx context.Context, t monitorTarget, maxAge int64) hostReading {
	key := t.monitorHost
	next := &hostCheck{done: make(chan struct{})}
	var last string
	for {
		v, loaded := s.hostChecks.LoadOrStore(key, next)
		if !loaded {
			break
		}
		prev := v.(*hostCheck)
		select {
		case <-ctx.Done():
			return hostReading{status: "timeout"}
		case <-prev.done:
		}
		r := prev.result
		if r.status != "ok" {
			return r
		}
		if slices.Contains(t.ids, r.source) && now()-r.at < maxAge {
			return r
		}
		if s.hostChecks.CompareAndSwap(key, prev, next) {
			last = r.source
			break
		}
	}
	next.result = s.sampleHost(ctx, t, last)
	close(next.done)
	if next.result.status != "ok" {
		s.hostChecks.CompareAndDelete(key, next)
	} else {
		// Also retire inactive machines and hosts that change name.
		time.AfterFunc(90*time.Second, func() { s.hostChecks.CompareAndDelete(key, next) })
	}
	return next.result
}

func (s *Server) sampleHost(ctx context.Context, t monitorTarget, last string) hostReading {
	if last == "" {
		// Restore the same source after a server restart.
		err := s.db.R.QueryRowContext(ctx, `SELECT agent_id FROM system_history WHERE owner_id=? AND host=?
 ORDER BY slot DESC,sampled_at DESC LIMIT 1`, t.owner, t.host).Scan(&last)
		if err != nil && err != sql.ErrNoRows {
			s.log.Warn("read host sampler", "err", err)
		}
	}
	if i := slices.Index(t.ids, last); i > 0 {
		t.ids[0], t.ids[i] = t.ids[i], t.ids[0]
	}
	r := hostReading{status: "offline"}
	for i, id := range t.ids[:min(len(t.ids), 2)] {
		if ctx.Err() != nil {
			return hostReading{status: "timeout"}
		}
		// Reserve the other half for a same-host fallback on mixed versions.
		probe := ctx
		if end, ok := ctx.Deadline(); ok && i == 0 && len(t.ids) > 1 {
			first, stop := context.WithTimeout(ctx, time.Until(end)/2)
			defer stop()
			probe = first
		}
		r.source = id
		r.sample, r.at, r.status = s.probeSystem(probe, t.monitorHost, id)
		if r.status != "offline" && r.status != "timeout" {
			break
		}
	}
	return r
}

func (s *Server) collectSystemHistory(ctx context.Context) {
	targets, err := s.monitorTargets(ctx, nil)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("list monitored hosts", "err", err)
		}
		return
	}
	var wg sync.WaitGroup
	workers := make(chan struct{}, 4)
	for _, t := range targets {
		if ctx.Err() != nil {
			break
		}
		workers <- struct{}{}
		wg.Add(1)
		go func() { defer wg.Done(); defer func() { <-workers }(); s.readHost(ctx, t, 20_000) }()
	}
	wg.Wait()
}

func (s *Server) systemMonitorLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.collectSystemHistory(ctx)
		}
	}
}
