package server

// v1.3.0 decision digest. A non-urgent decision is posted in its group as before, but not pushed
// on its own: at 09:00 and 18:00 each person gets one push listing the open decisions waiting for
// them. Urgent ones (urgent:true) are pushed at once, as before.

import (
	"fmt"
	"strings"
	"time"

	"pichat/internal/i18n"
)

var digestHours = []int{9, 18}

// decisionDigest runs from opsLoop; it sends a slot's digest once, in the first 15 minutes of
// the slot (a restart later in the hour doesn't send it again).
func (s *Server) decisionDigest(t time.Time) {
	t = t.In(s.loc)
	slot := -1
	for _, h := range digestHours {
		if t.Hour() == h && t.Minute() < 15 {
			slot = h
		}
	}
	if slot < 0 {
		return
	}
	key := fmt.Sprintf("digest|%s|%d", t.Format("2006-01-02"), slot)
	s.hopMu.Lock()
	_, done := s.agentNotice[key]
	if !done {
		s.agentNotice[key] = t
	}
	s.hopMu.Unlock()
	if done {
		return
	}
	type pending struct{ to, q string }
	var list []pending
	rows, err := s.db.R.Query(`SELECT ask_to, question FROM decisions WHERE status='open' AND urgent=0 ORDER BY created_at`)
	if err != nil {
		s.log.Error("decision digest", "err", err)
		return
	}
	for rows.Next() {
		var p pending
		if rows.Scan(&p.to, &p.q) == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	by := map[string][]string{}
	var order []string
	for _, p := range list {
		if by[p.to] == nil {
			order = append(order, p.to)
		}
		by[p.to] = append(by[p.to], p.q)
	}
	for _, to := range order {
		qs := by[to]
		lang := s.langOf(to)
		first := truncRunes(strings.Join(strings.Fields(qs[0]), " "), 60)
		body := first
		if len(qs) > 1 {
			body = i18n.T(lang, "%s 等 %d 件", first, len(qs))
		}
		go s.pushTo(to, pushPayload{Title: i18n.T(lang, "pichat：有 %d 件事等你决定", len(qs)), Body: body, URL: "/#/decisions", Tag: "decision-digest"})
	}
}
