package server

import "time"

// Two successful reads within the window distinguish repeated polling from a
// one-off inspection. A run token or a history lookup is not a receiving client.
type pollWindow struct{ previous, last time.Time }

func (s *Server) notePoll(a *actor) {
	if a.TokenKind != "agent" || !a.isAgent() {
		return
	}
	s.watchMu.Lock()
	s.polls[a.ID] = pollWindow{s.polls[a.ID].last, time.Now()}
	s.watchMu.Unlock()
}

// This is a display hint, not a promise that a push, reset or wake will arrive.
func (s *Server) ownerPresence(id string, online, disabled bool, seen int64) string {
	if disabled {
		return "offline"
	}
	if online {
		return "live"
	}
	s.watchMu.Lock()
	p := s.polls[id]
	s.watchMu.Unlock()
	if time.Since(p.last) < watchGrace && p.last.Sub(p.previous) < watchGrace {
		return "polling"
	}
	if time.Since(p.last) < watchGrace || time.Since(time.UnixMilli(seen)) < 2*time.Minute {
		return "recent"
	}
	return "offline"
}
