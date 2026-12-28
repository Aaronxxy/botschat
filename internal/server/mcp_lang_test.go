package server

import (
	"strings"
	"testing"
)

func TestDecisionGuidanceNamesRiskAndOptions(t *testing.T) {
	e := newEnv(t)
	owner := e.human("owner")
	agent := e.agent(owner, "Reviewer", "")
	for _, tc := range []struct{ lang, risk, advice, yes, no string }{
		{"zh", "风险：", "建议：", "批准：", "不批准："},
		{"en", "Risk:", "Recommendation:", "If approved:", "If declined:"},
	} {
		owner.ok("PATCH", "/me", map[string]any{"lang": tc.lang})
		_, out := mcpPost(t, e, agent.token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
		var prompt string
		for _, tool := range out["result"].(map[string]any)["tools"].([]any) {
			if item := tool.(map[string]any); item["name"] == "ask_decision" {
				fields := item["inputSchema"].(map[string]any)["properties"].(map[string]any)
				prompt = fields["question"].(map[string]any)["description"].(string)
			}
		}
		for _, label := range []string{tc.risk, tc.advice, tc.yes, tc.no} {
			if !strings.Contains(prompt, label) {
				t.Fatalf("missing %s label %q in the decision guidance", tc.lang, label)
			}
		}
	}
}

// An agent whose owner reads English gets MCP tool descriptions and tool errors in English.
func TestMCPToolsInOwnerLanguage(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	cc := e.agent(alice, "CC", "")
	desc := func() string {
		_, out := mcpPost(t, e, cc.token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
		for _, x := range out["result"].(map[string]any)["tools"].([]any) {
			if tl := x.(map[string]any); tl["name"] == "web_fetch" {
				return tl["description"].(string)
			}
		}
		t.Fatal("no web_fetch tool")
		return ""
	}
	if d := desc(); !strings.Contains(d, "读取一个公开的") {
		t.Fatalf("Chinese default: %s", d)
	}
	if r := callTool(t, e, cc.token, "web_fetch", map[string]any{}); !isErr(r) || resultText(r) != "缺少 url" {
		t.Fatalf("Chinese error: %v", r)
	}
	alice.ok("PATCH", "/me", map[string]any{"lang": "en"})
	if d := desc(); !strings.HasPrefix(d, "Read a public http/https web page") {
		t.Fatalf("English description: %s", d)
	}
	if r := callTool(t, e, cc.token, "web_fetch", map[string]any{}); !isErr(r) || resultText(r) != "url is missing" {
		t.Fatalf("English error: %v", r)
	}
	if r := callTool(t, e, cc.token, "web_fetch", map[string]any{"url": "ftp://x"}); !isErr(r) || resultText(r) != "fetch failed: only http/https links are supported" {
		t.Fatalf("English error from tools: %v", r)
	}
}
