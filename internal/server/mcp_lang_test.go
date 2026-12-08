package server

import (
	"strings"
	"testing"
)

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
