package server

import (
	"strings"
	"testing"
)

// Behind Cloudflare Access the pairing instruction carries the service token in both languages.
func TestPairInstructionWithCFAccess(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	if got := alice.ok("POST", "/pairing-codes", nil)["instruction"].(string); strings.Contains(got, "CF-Access") {
		t.Fatalf("no token configured, yet the instruction mentions Access: %.80s", got)
	}

	t.Setenv("PICHAT_CF_ACCESS_ID", "id-123.access")
	t.Setenv("PICHAT_CF_ACCESS_SECRET", "s3cret")
	zh := alice.ok("POST", "/pairing-codes", nil)["instruction"].(string)
	for _, want := range []string{"CF-Access-Client-Id: id-123.access", "CF-Access-Client-Secret: s3cret", `{"id":"id-123.access","secret":"s3cret"}`, "请在终端依次执行"} {
		if !strings.Contains(zh, want) {
			t.Fatalf("Chinese instruction lacks %q:\n%s", want, zh)
		}
	}
	alice.ok("PATCH", "/me", map[string]any{"lang": "en"})
	en := alice.ok("POST", "/pairing-codes", nil)["instruction"].(string)
	for _, want := range []string{"CF-Access-Client-Secret: s3cret", "Run these commands", "/skill.md?lang=en"} {
		if !strings.Contains(en, want) {
			t.Fatalf("English instruction lacks %q:\n%s", want, en)
		}
	}
	if strings.Contains(en, "%!") {
		t.Fatalf("format error in English instruction:\n%s", en)
	}
}
