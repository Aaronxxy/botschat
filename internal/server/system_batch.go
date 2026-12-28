package server

import (
	"context"
	"strings"
	"time"
)

const systemBatchLimit = 12

type batchHost struct {
	monitorTarget
	refs []string // requested agent IDs representing this machine
}

// Resolve IDs against a single owner-scoped roster. Group by reported host,
// retaining offline representatives and separating unnamed connections.
func (s *Server) batchHosts(c *ctx) ([]*batchHost, bool, error) {
	ids := strings.Split(c.r.URL.Query().Get("ids"), ",")
	if len(ids) > systemBatchLimit || ids[0] == "" {
		return nil, false, badRequest("expected 1 to 12 agent IDs")
	}
	ctx := c.r.Context()
	var enabled bool
	if err := s.db.R.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM system_monitors WHERE owner_id=?)", c.a.ID).Scan(&enabled); err != nil {
		return nil, false, err
	}
	rows, err := s.db.R.QueryContext(ctx, `SELECT id,COALESCE(runtime_host,''),disabled FROM principals
 WHERE kind='agent' AND owner_id=? AND deleted_at IS NULL ORDER BY created_at,id`, c.a.ID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	byID := map[string]*batchHost{}
	named := map[string]*batchHost{}
	for rows.Next() {
		var id, host string
		var disabled bool
		if err := rows.Scan(&id, &host, &disabled); err != nil {
			return nil, false, err
		}
		g := named[host]
		if g == nil {
			g = &batchHost{monitorTarget: monitorTarget{monitorHost: monitorHost{c.a.ID, host}}}
			if host != "" {
				named[host] = g
			}
		}
		byID[id] = g
		if !disabled && s.hub.online(id) {
			g.ids = append(g.ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	var hosts []*batchHost
	for _, id := range ids {
		g := byID[id]
		if g == nil {
			return nil, false, errf(404, "not_found", "没有这个 agent")
		}
		if len(g.refs) == 0 {
			hosts = append(hosts, g)
		}
		g.refs = append(g.refs, id)
	}
	return hosts, enabled, nil
}

func (s *Server) batchSystemHistory(c *ctx) (any, error) {
	hosts, enabled, err := s.batchHosts(c)
	if err != nil {
		return nil, err
	}
	at := now()
	window := c.r.URL.Query().Get("range")
	result := obj{}
	for _, g := range hosts {
		key := g.host
		if key == "" {
			key = "@" + g.refs[0]
		}
		history, err := s.hostHistory(c.r.Context(), g.owner, key, window, enabled, at)
		if err != nil {
			return nil, err
		}
		for _, id := range g.refs {
			result[id] = history
		}
	}
	return obj{"enabled": enabled, "hosts": result, "now": at}, nil
}

func (s *Server) batchSystemChecks(c *ctx) (any, error) {
	hosts, enabled, err := s.batchHosts(c)
	if err != nil {
		return nil, err
	}
	// Allow for network jitter around the scheduled minute. Fast mode and
	// explicit refreshes still share the standard 15-second host cache.
	age := int64(55_000)
	if enabled {
		age = 75_000
	}
	if c.r.URL.Query().Get("fast") == "1" {
		age = historySlot
	}
	type answer struct {
		group   *batchHost
		reading hostReading
	}
	result := obj{}
	queue := make(chan *batchHost, len(hosts))
	answers := make(chan answer, len(hosts))
	for _, g := range hosts {
		status := "offline"
		if len(g.ids) > 0 {
			queue <- g
			status = "timeout"
		}
		for _, id := range g.refs {
			result[id] = obj{"status": status}
		}
	}
	close(queue)
	pending := len(queue)
	// Reserve time for every wave, even if the first four listeners are old
	// and never reply. Keep the same batch deadline and concurrency limit.
	const parallel, budget = 4, 4 * time.Second
	ctx, cancel := context.WithTimeout(c.r.Context(), budget)
	defer cancel()
	deadline, _ := ctx.Deadline()
	waves := max(1, (pending+parallel-1)/parallel)
	perHost := budget / time.Duration(waves)
	for range min(parallel, pending) {
		go func() {
			for g := range queue {
				if ctx.Err() != nil {
					return
				}
				// Closing one tab must not cancel a named probe shared with
				// other viewers. Its own deadline still frees the worker.
				parent := ctx
				if g.host != "" {
					parent = context.WithoutCancel(ctx)
				}
				probe, stop := context.WithTimeout(parent, min(perHost, time.Until(deadline)))
				var r hostReading
				if g.host == "" {
					r.source = g.ids[0]
					r.sample, r.at, r.status = s.probeSystem(probe, g.monitorHost, r.source)
				} else {
					r = s.readHost(probe, g.monitorTarget, age)
				}
				stop()
				answers <- answer{g, r}
			}
		}()
	}
	for pending > 0 {
		select {
		case <-ctx.Done():
			pending = 0
		case a := <-answers:
			pending--
			r := a.reading
			value := obj{"status": r.status}
			if r.status == "ok" {
				r.sample.ListenerRSS = 0
				value["sample"], value["sampledAt"], value["source"] = r.sample, r.at, r.source
			}
			for _, id := range a.group.refs {
				result[id] = value
			}
		}
	}
	return obj{"enabled": enabled, "hosts": result, "now": now()}, nil
}
