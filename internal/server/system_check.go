package server

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"pichat/internal/store"
)

// Only these measurements may cross the listener boundary. No paths, command
// output or process lists. A zero total means the reading is unavailable.
type systemSample struct {
	CPUPct        *float64 `json:"cpuPct,omitempty"`
	CPUCores      float64  `json:"cpuCores,omitempty"`
	Quota         bool     `json:"quota,omitempty"`
	MemTotal      uint64   `json:"memTotal,omitempty"`
	MemAvailable  uint64   `json:"memAvailable,omitempty"`
	DiskTotal     uint64   `json:"diskTotal,omitempty"`
	DiskAvailable uint64   `json:"diskAvailable,omitempty"`
	ListenerRSS   uint64   `json:"listenerRSS,omitempty"`
	Uptime        uint64   `json:"uptime,omitempty"`
	CPUWindowMs   uint32   `json:"cpuWindowMs,omitempty"`
	EventWindowMs uint32   `json:"eventWindowMs,omitempty"`
	PidsCurrent   *uint64  `json:"pidsCurrent,omitempty"`
	PidsMax       *uint64  `json:"pidsMax,omitempty"`
	PidsDenied    *uint64  `json:"pidsDenied,omitempty"`
	OOMKills      *uint64  `json:"oomKills,omitempty"`
	ThrottledPct  *float64 `json:"throttledPct,omitempty"`
	InodeTotal    uint64   `json:"inodeTotal,omitempty"`
	InodeFree     *uint64  `json:"inodeFree,omitempty"`
	PSIGroup      bool     `json:"psiGroup,omitempty"`
	PSICPU        *float64 `json:"psiCpu,omitempty"`
	PSIMemory     *float64 `json:"psiMemory,omitempty"`
	PSIIO         *float64 `json:"psiIO,omitempty"`
}

type systemCheck struct {
	id    string
	owner string
	reply chan systemSample
}

func (s *Server) requestSystemCheck(c *ctx) (any, error) {
	id := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, id); err != nil {
		return nil, err
	}
	ctx := c.r.Context()
	host := monitorHost{owner: c.a.ID}
	if err := s.db.R.QueryRowContext(ctx, "SELECT COALESCE(runtime_host,'') FROM principals WHERE id=? AND owner_id=?", id, c.a.ID).Scan(&host.host); err != nil {
		return nil, err
	}
	var r hostReading
	if host.host == "" {
		// Never assume two listeners without a host name share a machine.
		r.source = id
		r.sample, r.at, r.status = s.probeSystem(ctx, host, id)
	} else {
		targets, err := s.monitorTargets(ctx, &host)
		if err != nil {
			return nil, err
		}
		if len(targets) == 0 {
			return obj{"status": "offline"}, nil
		}
		r = s.readHost(ctx, targets[0], historySlot)
	}
	if r.status != "ok" {
		return obj{"status": r.status}, nil
	}
	result := obj{"status": "ok", "sample": r.sample, "sampledAt": r.at, "source": r.source}
	// The browser can inspect a different row on the same refresh. Only
	// read the requested summary, and never send its ID to the listener.
	target := id
	if q := c.r.URL.Query(); q.Has("healthAgent") {
		target = q.Get("healthAgent")
		if target == "" || (target != id && s.ownAgent(s.db.R, c.a, target) != nil) {
			return result, nil
		}
	}
	if health, err := s.checkHealth(target); err == nil {
		result["health"] = health
		if target != id || target != r.source {
			result["healthAgent"] = target
		}
	} else {
		s.log.Warn("system check summary", "err", err)
	}
	return result, nil
}

// Both foreground and scheduled samples share one in-flight limit. No wake,
// run, model call or group broadcast is involved.
func (s *Server) probeSystem(ctx context.Context, host monitorHost, id string) (systemSample, int64, string) {
	if !s.hub.online(id) {
		return systemSample{}, 0, "offline"
	}
	check := &systemCheck{store.NewID("sc_"), host.owner, make(chan systemSample, 1)}
	if _, loaded := s.systemChecks.LoadOrStore(id, check); loaded {
		return systemSample{}, 0, "busy"
	}
	defer s.systemChecks.Delete(id)
	if !s.rl.allow("system-check:"+id, 12, time.Minute) {
		return systemSample{}, 0, "busy"
	}
	s.hub.send(id, encodeEvent(0, "system_check", obj{"id": check.id}))
	select {
	case sample := <-check.reply:
		at := now()
		if err := s.saveSystemPoint(host, id, at, sample); err != nil {
			s.log.Warn("record system sample", "err", err)
		}
		return sample, at, "ok"
	case <-time.After(5 * time.Second):
		return systemSample{}, 0, "timeout"
	case <-ctx.Done():
		return systemSample{}, 0, "timeout"
	}
}

func (s *Server) reportSystemCheck(c *ctx) (any, error) {
	var req struct {
		ID     string
		Sample *systemSample
	}
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	v, ok := s.systemChecks.Load(c.a.ID)
	if !ok {
		return obj{"accepted": false}, nil
	}
	check := v.(*systemCheck)
	m := req.Sample
	if req.ID != check.id || check.owner != c.a.OwnerID || m == nil ||
		m.MemAvailable > m.MemTotal || m.DiskAvailable > m.DiskTotal ||
		m.CPUCores < 0 || m.CPUCores > 1e6 || (m.InodeFree != nil && *m.InodeFree > m.InodeTotal) {
		return obj{"accepted": false}, nil
	}
	for _, pct := range []*float64{m.CPUPct, m.ThrottledPct, m.PSICPU, m.PSIMemory, m.PSIIO} {
		if pct != nil && (*pct < 0 || *pct > 100) {
			return obj{"accepted": false}, nil
		}
	}
	select {
	case check.reply <- *m:
		return obj{"accepted": true}, nil
	default:
		return obj{"accepted": false}, nil
	}
}

// Read only this agent's active jobs and a bounded, indexed run history. Do
// not forward job labels, activity text, raw diagnostics or failure messages.
type checkDiagnostics struct {
	MCPMaxMs      int64 `json:"mcpMaxMs"`
	AuthWaitMs    int64 `json:"authWaitMs"`
	MCPCalls      int64 `json:"mcpCalls"`
	MCPErrors     int64 `json:"mcpErrors"`
	MCPMs         int64 `json:"mcpMs"`
	SSEReconnects int64 `json:"sseReconnects"`
}

type agentHealth struct {
	Now            int64             `json:"now"`
	Working        int               `json:"working"`
	ActivityAt     int64             `json:"activityAt,omitempty"`
	Running        int               `json:"running"`
	Queued         int               `json:"queued"`
	OldestQueuedAt int64             `json:"oldestQueuedAt,omitempty"`
	WaitMemory     bool              `json:"waitMemory,omitempty"`
	WaitTime       bool              `json:"waitTime,omitempty"`
	Recent         int               `json:"recent"`
	Succeeded      int               `json:"succeeded"`
	Streak         int               `json:"streak"`
	LastSuccessAt  int64             `json:"lastSuccessAt,omitempty"`
	LastFailureAt  int64             `json:"lastFailureAt,omitempty"`
	LastFailure    string            `json:"lastFailure,omitempty"`
	LastDurationMs int64             `json:"lastDurationMs,omitempty"`
	Diagnostics    *checkDiagnostics `json:"diagnostics,omitempty"`
}

// Inspect a different agent without sampling its machine or resetting the
// listener's CPU and event baselines. Works for offline agents too.
func (s *Server) getAgentHealth(c *ctx) (any, error) {
	id := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, id); err != nil {
		return nil, err
	}
	return s.checkHealth(id)
}

func (s *Server) checkHealth(id string) (agentHealth, error) {
	h := agentHealth{Now: now()}
	s.work.mu.Lock()
	for _, group := range s.work.m {
		if e := group[id]; e != nil {
			h.Working++
			h.ActivityAt = max(h.ActivityAt, e.activityAt)
		}
	}
	s.work.mu.Unlock()
	jobs, err := s.db.R.Query(`SELECT queued, started_at, wait_note FROM jobs WHERE agent_id=? AND status='running' ORDER BY started_at`, id)
	if err != nil {
		return h, err
	}
	defer jobs.Close()
	for jobs.Next() {
		var queued bool
		var started int64
		var wait string
		if err := jobs.Scan(&queued, &started, &wait); err != nil {
			return h, err
		}
		if !queued {
			h.Running++
			continue
		}
		if h.Queued == 0 {
			h.OldestQueuedAt = started
			// cmdJob reports the configured gates, not the current queue position.
			h.WaitMemory = strings.Contains(wait, "空闲内存") // i18n-ignore
			h.WaitTime = strings.Contains(wait, "以后")     // i18n-ignore
		}
		h.Queued++
	}
	if err := jobs.Err(); err != nil {
		return h, err
	}

	rows, err := s.db.R.Query(`SELECT ok, created_at, detail, duration_ms, diagnostics FROM runs WHERE agent_id=? ORDER BY created_at DESC, id DESC LIMIT 20`, id)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var ok bool
		var at, duration int64
		var detail, diag string
		if err := rows.Scan(&ok, &at, &detail, &duration, &diag); err != nil {
			return h, err
		}
		if ok {
			h.Succeeded++
			if h.LastSuccessAt == 0 {
				h.LastSuccessAt = at
			}
		} else {
			kind, _, _ := failKind(detail)
			if kind == "requeued" {
				continue
			}
			if h.Succeeded == 0 {
				h.Streak++
			}
			if h.LastFailure == "" {
				h.LastFailure, h.LastFailureAt = kind, at
			}
		}
		if h.Recent == 0 {
			h.LastDurationMs = duration
			var d *checkDiagnostics
			if diag != "" && diag != "{}" && json.Unmarshal([]byte(diag), &d) == nil {
				h.Diagnostics = d
			}
		}
		h.Recent++
	}
	return h, rows.Err()
}
