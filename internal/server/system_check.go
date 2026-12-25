package server

import (
	"context"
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
		return systemSample{}, 0, "cancelled"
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
