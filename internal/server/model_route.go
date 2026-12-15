package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"pichat/internal/store"
)

// An empty policy preserves the normal model/effort. No remote URL or secret can
// be set from here. Listener-only provider settings determine eligible routes.
type routingPolicy struct {
	BriefModel     string `json:"briefModel,omitempty"`
	BriefsDisabled bool   `json:"briefsDisabled,omitempty"`
	RoutineModel   string `json:"routineModel,omitempty"`
	RoutineEffort  string `json:"routineEffort,omitempty"`
	ComplexModel   string `json:"complexModel,omitempty"`
	ComplexEffort  string `json:"complexEffort,omitempty"`
	FallbackModel  string `json:"fallbackModel,omitempty"`
	Pool           string `json:"pool,omitempty"`
}

var poolName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,47}$`)
var routeHash = regexp.MustCompile(`^[a-f0-9]{32}$`)
var providerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)

func (p routingPolicy) validate() error {
	for _, m := range []string{p.BriefModel, p.RoutineModel, p.ComplexModel, p.FallbackModel} {
		if m == "" {
			continue
		}
		if !modelRe.MatchString(m) {
			return badRequest("模型名只能用字母、数字和 . _ : / @ [ ] -，最多 100 个字符")
		}
		if provider, model, ok := strings.Cut(m, "::"); ok && (!providerName.MatchString(provider) || !modelRe.MatchString(model) || strings.Contains(model, "::")) {
			return badRequest("无效的模型提供方或模型名")
		}
	}
	if p.FallbackModel != "" && !strings.Contains(p.FallbackModel, "::") {
		return badRequest("备用模型需要显式指定独立的 provider::model")
	}
	if !effortOK[p.RoutineEffort] || !effortOK[p.ComplexEffort] {
		return badRequest("推理档位只能是 minimal、low、medium、high、xhigh、max，或留空用默认")
	}
	if p.Pool != "" && !poolName.MatchString(p.Pool) {
		return badRequest("共享线路名称限 1 到 48 个英文字母、数字、点、横线或下划线")
	}
	return nil
}
func parseRouting(raw string) routingPolicy {
	var p routingPolicy
	if json.Unmarshal([]byte(raw), &p) != nil || p.validate() != nil {
		return routingPolicy{}
	}
	return p
}
func (s *Server) setRouting(id string, p routingPolicy) error {
	if err := p.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if _, err = s.db.W.Exec(`UPDATE principals SET routing=? WHERE id=?`, string(data), id); err != nil {
		return err
	}
	s.hub.send(id, encodeEvent(0, "config", obj{"routing": p}))
	return nil
}

type routeSignal struct {
	Route  string `json:"route"` // opaque digest, no API keys, models or URLs
	Action string `json:"action"`
	Reason string `json:"reason"`
	Lease  string `json:"lease"`
}

type circuit struct {
	failures            int
	probeAt, leaseUntil int64
	lease               string
}

func loadCircuit(q querier, owner, route string) (c circuit, err error) {
	err = q.QueryRow(`SELECT failures,probe_at,lease,lease_until FROM model_circuits WHERE owner_id=? AND route=?`, owner, route).Scan(&c.failures, &c.probeAt, &c.lease, &c.leaseUntil)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}
func (c circuit) wait(t int64) int64 { return max(0, max(c.probeAt, c.leaseUntil)-t) }

// One healthy job does not need a write or lease. After an outage only the
// holder of the recovery lease can close or extend the circuit. A stale
// in-flight response must never cancel another worker's cooldown.
func (s *Server) modelRoute(c *ctx) (any, error) {
	var sig routeSignal
	if err := c.decode(&sig); err != nil {
		return nil, err
	}
	if !routeHash.MatchString(sig.Route) || len(sig.Lease) > 100 {
		return nil, badRequest("无效的模型线路")
	}
	switch sig.Action {
	case "check", "peek", "release", "success", "renew":
	case "fail":
		switch sig.Reason {
		case "exhausted", "overload", "unavailable":
		default:
			return nil, badRequest("无效的模型线路状态")
		}
	default:
		return nil, badRequest("无效的模型线路状态")
	}
	owner, route := c.a.OwnerID, sig.Route
	if sig.Action == "check" || sig.Action == "peek" {
		cur, err := loadCircuit(s.db.R, owner, route)
		if err != nil {
			return nil, err
		}
		wait := cur.wait(now())
		if cur.failures == 0 || wait > 0 || sig.Action == "peek" {
			return obj{"allow": cur.failures == 0, "waitMs": wait}, nil
		}
	}
	result := obj{}
	err := s.tx(func(tx *sql.Tx, _ *[]func()) error {
		cur, err := loadCircuit(tx, owner, route)
		if err != nil {
			return err
		}
		t := now()
		grant := sig.Lease != "" && sig.Lease == cur.lease
		result = obj{"allow": cur.failures == 0, "waitMs": cur.wait(t)}
		switch sig.Action {
		case "check":
			if cur.failures == 0 || cur.wait(t) > 0 {
				return nil
			}
			cur.lease = store.RandString(18)
			cur.leaseUntil = t + 120000
			result = obj{"allow": true, "lease": cur.lease}
		case "renew":
			if !grant {
				return nil
			}
			cur.leaseUntil = t + 120000
			result = obj{"allow": true, "lease": cur.lease}
		case "success":
			if !grant {
				return nil
			}
			_, err := tx.Exec(`DELETE FROM model_circuits WHERE owner_id=? AND route=?`, owner, route)
			result = obj{"allow": true, "recovered": true}
			return err
		case "release":
			if !grant {
				return nil
			}
			cur.lease, cur.leaseUntil = "", 0
			cur.probeAt = t + 5000
		case "fail":
			if !grant && (sig.Lease != "" || cur.failures > 0) {
				return nil
			}
			base := int64(30)
			if sig.Reason == "exhausted" {
				base = 90
			}
			delay := min(15*60, base<<min(cur.failures, 5)) * time.Second.Milliseconds()
			cur.failures++
			cur.probeAt = t + delay
			cur.lease, cur.leaseUntil = "", 0
			result = obj{"allow": false, "waitMs": delay, "announce": cur.failures == 1}
		}
		_, err = tx.Exec(`INSERT INTO model_circuits(owner_id,route,failures,probe_at,lease,lease_until) VALUES(?,?,?,?,?,?)
   ON CONFLICT(owner_id,route) DO UPDATE SET failures=excluded.failures,probe_at=excluded.probe_at,
   lease=excluded.lease,lease_until=excluded.lease_until`, owner, route, cur.failures, cur.probeAt, cur.lease, cur.leaseUntil)
		return err
	})
	if err == nil && result["announce"] == true && s.rl.allow("alert:route:"+owner, 12, time.Hour) {
		s.alertOwner(c.a.ID, owner, s.ta(c.a, "模型线路暂不可用，已暂停同线路的新请求。队列保留，冷却后只允许一次恢复探测。请检查网关账号和额度。"), s.ta(c.a, "模型线路暂停"))
		result["notified"] = true
	}
	return result, err
}
