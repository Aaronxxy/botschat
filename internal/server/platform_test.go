package server

import (
	"strings"
	"testing"
)

// Codex agents keep their platform; other short names are kept (v1.5.3), invalid ones become "other";
// the pairing text lists codex.
func TestPairPlatformCodex(t *testing.T) {
	e := newEnv(t)
	h := e.human("alice")
	for _, c := range []struct{ in, want string }{{"codex", "codex"}, {"pi", "pi"}, {"kiro", "kiro"}, {"Bad Name!", "other"}, {"", "other"}} {
		pc := h.ok("POST", "/pairing-codes", map[string]any{})
		if ins, _ := pc["instruction"].(string); !strings.Contains(ins, "--agent claude|pi|codex|agy") {
			t.Fatalf("instruction does not mention codex: %q", ins)
		}
		r := e.anon().ok("POST", "/pair", map[string]any{"code": pc["code"], "name": "bot-" + c.in, "platform": c.in})
		a := &client{e: e, hc: h.hc, token: r["token"].(string)}
		if got := a.ok("GET", "/me", nil)["platform"]; got != c.want {
			t.Fatalf("platform %q: got %v, want %s", c.in, got, c.want)
		}
	}
}

// v1.5.3: the listener reports what the agent really runs; an invalid or missing value keeps the old one.
func TestRuntimeReportsPlatform(t *testing.T) {
	e := newEnv(t)
	h := e.human("alice")
	pc := h.ok("POST", "/pairing-codes", map[string]any{})
	r := e.anon().ok("POST", "/pair", map[string]any{"code": pc["code"], "name": "qc", "platform": "claude_code"})
	a := &client{e: e, hc: h.hc, token: r["token"].(string)}
	for _, c := range []struct{ in, want string }{{"orca", "orca"}, {"", "orca"}, {"<script>", "orca"}, {"kiro", "kiro"}} {
		a.ok("PUT", "/me/runtime", map[string]any{"state": "idle", "platform": c.in})
		if got := a.ok("GET", "/me", nil)["platform"]; got != c.want {
			t.Fatalf("report %q: got %v, want %s", c.in, got, c.want)
		}
	}
}
