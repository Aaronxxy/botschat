package server

// v1.4.0 interface language. The admin page sets the instance default (tool_settings 'ui.lang',
// zh unless set); each person may pick their own (principals.lang, '' = the instance default).
// An agent follows its owner. API errors, group system messages and agent prompts use it.

import (
	"net/http"

	"pichat/internal/i18n"
)

// loadLang reads the instance default into memory.
func (s *Server) loadLang() {
	var v string
	s.db.R.QueryRow(`SELECT COALESCE(value,'') FROM tool_settings WHERE key='ui.lang'`).Scan(&v)
	if v = i18n.Norm(v); v == "" {
		v = "zh"
	}
	s.uiLang.Store(v)
}

// instanceLang is the instance default language: zh or en.
func (s *Server) instanceLang() string {
	if v, _ := s.uiLang.Load().(string); v != "" {
		return v
	}
	return "zh"
}

// reqLang is the language for a request: the caller's own setting, else the X-Pichat-Lang header
// (the web app sends the language it shows, also before login), else the instance default.
func (s *Server) reqLang(r *http.Request, a *actor) string {
	if a != nil && a.Lang != "" {
		return a.Lang
	}
	if l := i18n.Norm(r.Header.Get("X-Pichat-Lang")); l != "" {
		return l
	}
	return s.instanceLang()
}

// langOf is a principal's language: a person's own setting, an agent's owner's, else the
// instance default.
func (s *Server) langOf(id string) string {
	var l string
	s.db.R.QueryRow(`SELECT CASE WHEN p.kind='human' THEN p.lang ELSE COALESCE(o.lang,'') END
		FROM principals p LEFT JOIN principals o ON o.id=p.owner_id WHERE p.id=?`, id).Scan(&l)
	if l = i18n.Norm(l); l != "" {
		return l
	}
	return s.instanceLang()
}

// actorLang is langOf for an authenticated caller without a query.
func (s *Server) actorLang(a *actor) string {
	if a != nil && a.Lang != "" {
		return a.Lang
	}
	return s.instanceLang()
}

// t formats a message in the instance language (group system messages and other text that
// everyone in a group sees).
func (s *Server) t(format string, args ...any) string {
	return i18n.T(s.instanceLang(), format, args...)
}

func (s *Server) adminLang(c *ctx) (any, error) {
	return obj{"lang": s.instanceLang()}, nil
}

// putAdminLang: PUT /admin/lang {lang: zh|en}.
func (s *Server) putAdminLang(c *ctx) (any, error) {
	var req struct{ Lang string }
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	l := i18n.Norm(req.Lang)
	if l == "" {
		return nil, badRequest("语言只能是 zh 或 en")
	}
	if err := s.setSetting(s.db.W, "ui.lang", &l, nil); err != nil {
		return nil, err
	}
	s.uiLang.Store(l)
	return obj{"lang": l}, nil
}

// ta formats a message in an actor's language (MCP tool results and other text for one caller).
func (s *Server) ta(a *actor, format string, args ...any) string {
	return i18n.T(s.actorLang(a), format, args...)
}
