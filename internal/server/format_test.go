package server

import "testing"

// v1.2.3: an agent's literal \n (from `send "a\n\nb"` in a shell) becomes a line break; code
// spans, text that already has line breaks, and people's messages are left as written.
func TestUnescapeNewlines(t *testing.T) {
	for in, want := range map[string]string{
		`结论先说\n\n三个号`:                "结论先说\n\n三个号",
		`a\r\nb`:                     "a\nb",
		"已经有换行\n这里的 \\n 不动":          "已经有换行\n这里的 \\n 不动",
		"用 `printf 'x\\n'` 打印\\n下一行": "用 `printf 'x\\n'` 打印\n下一行",
		`没有转义`:                       `没有转义`,
	} {
		if got := unescapeNewlines(in); got != want {
			t.Errorf("unescapeNewlines(%q) = %q, want %q", in, got, want)
		}
	}

	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	bot := e.agent(alice, "Bot", gid)
	m := bot.send(gid, map[string]any{"text": `第一段\n\n第二段`})["message"].(map[string]any)
	if m["text"] != "第一段\n\n第二段" {
		t.Fatalf("agent message: %q", m["text"])
	}
	h := alice.send(gid, map[string]any{"text": `人写的 \n 原样`, "ignoreNew": true})["message"].(map[string]any)
	if h["text"] != `人写的 \n 原样` {
		t.Fatalf("human message changed: %q", h["text"])
	}
}
