package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSkillsInEnglish(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)

	get := func(path string) string {
		r, err := http.Get(e.ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if doc := get("/skill.md?lang=en"); strings.ContainsAny(doc, "请读群消息") || !strings.Contains(doc, e.s.cfg.PublicURL+"/api/v1") {
		t.Fatalf("English skill.md: %.200s", doc)
	}
	if doc := get("/skill.md"); !strings.Contains(doc, "群") {
		t.Fatalf("Chinese skill.md by default: %.200s", doc)
	}

	selfCheck := func() string {
		for _, x := range a1.ok("GET", "/me/skills", nil)["skills"].([]any) {
			if m := x.(map[string]any); m["name"] == "self-check" {
				return m["body"].(string)
			}
		}
		t.Fatal("no self-check skill")
		return ""
	}
	if b := selfCheck(); !strings.Contains(b, "交付前自查") {
		t.Fatalf("Chinese default: %.100s", b)
	}
	alice.ok("PATCH", "/me", map[string]any{"lang": "en"})
	if b := selfCheck(); strings.Contains(b, "交付") || !strings.Contains(b, "#") {
		t.Fatalf("English for an English owner: %.100s", b)
	}
}
