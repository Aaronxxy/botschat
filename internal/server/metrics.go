package server

import (
	"sync"
	"sync/atomic"
	"time"
)

// All public counters are process totals. No agent IDs, URLs, tool names,
// arguments, result text or token hashes belong in /healthz.
type timing struct {
	count, total, longest, slow, errors atomic.Int64
}

func (m *timing) observe(d time.Duration, failed bool) {
	m.count.Add(1)
	m.total.Add(int64(d))
	for v := m.longest.Load(); v < int64(d); v = m.longest.Load() {
		if m.longest.CompareAndSwap(v, int64(d)) {
			break
		}
	}
	if d >= time.Second {
		m.slow.Add(1)
	}
	if failed {
		m.errors.Add(1)
	}
}

func (m *timing) snapshot() obj {
	return obj{"count": m.count.Load(), "totalMs": time.Duration(m.total.Load()).Milliseconds(),
		"maxMs": time.Duration(m.longest.Load()).Milliseconds(), "slow": m.slow.Load(), "errors": m.errors.Load()}
}

type streamMetrics struct {
	active, opened, closed, reconnects, replayed, resyncs, writeErrors atomic.Int64
}

func (m *streamMetrics) snapshot() obj {
	return obj{"active": m.active.Load(), "opened": m.opened.Load(), "closed": m.closed.Load(),
		"reconnects": m.reconnects.Load(), "replayed": m.replayed.Load(), "resyncs": m.resyncs.Load(), "writeErrors": m.writeErrors.Load()}
}

type runTimings struct {
	authWait, mcp, longest time.Duration
	calls, errors          int64
	last                   time.Time
}

type metrics struct {
	authWait, mcp timing
	timeouts      atomic.Int64
	streams       streamMetrics
	mu            sync.Mutex
	runs          map[[2]string]runTimings
}

func (s *Server) stats(ok bool) obj {
	m := &s.metrics
	auth := m.authWait.snapshot()
	auth["timeouts"] = m.timeouts.Load()
	return obj{"ok": ok, "read": poolStats(s.db.R), "write": poolStats(s.db.W), "authWait": auth, "sse": m.streams.snapshot(), "mcp": m.mcp.snapshot()}
}

// Keep in-flight diagnostics out of the SQLite write path. A listener crash
// or a legacy client that never reports must not cause unbounded retention.
func (m *metrics) measure(a *actor, wait, elapsed time.Duration, failed bool) {
	if a.ExecutionID == "" || a.TokenKind != "run" {
		return
	}
	k := [2]string{a.ID, a.ExecutionID}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runs == nil {
		m.runs = make(map[[2]string]runTimings)
	}
	t := time.Now()
	v, exists := m.runs[k]
	if !exists && len(m.runs) >= 2048 {
		for key, item := range m.runs {
			if t.Sub(item.last) > time.Hour {
				delete(m.runs, key)
			}
		}
		if len(m.runs) >= 2048 {
			return
		}
	}
	v.last = t
	v.authWait += wait
	if elapsed > 0 {
		v.calls++
		v.mcp += elapsed
		v.longest = max(v.longest, elapsed)
		if failed {
			v.errors++
		}
	}
	m.runs[k] = v
}

func (m *metrics) finish(agent, execution string, reconnects int64) obj {
	if execution == "" {
		return nil
	}
	k := [2]string{agent, execution}
	m.mu.Lock()
	v := m.runs[k]
	delete(m.runs, k)
	m.mu.Unlock()
	return obj{"authWaitMs": v.authWait.Milliseconds(), "mcpMs": v.mcp.Milliseconds(), "mcpMaxMs": v.longest.Milliseconds(),
		"mcpCalls": v.calls, "mcpErrors": v.errors, "sseReconnects": min(max(reconnects, 0), 1000000)}
}
