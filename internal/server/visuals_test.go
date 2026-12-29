package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"
)

func TestVisualReplyLifecycle(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("test")
	a := e.agent(h, "Animator", g)
	b := e.agent(h, "Bob", g)
	ask := h.send(g, obj{"text": "@Animator show the plot"})["message"].(obj)
	block := "```pichat-visualize {\"mode\":\"wide\",\"title\":\"plot\"}\r\n<style>@media (max-width: 320px){}</style>\r\n<script>let s='@Bob @all ?'</script>\r\n```"
	text := "visible **text**\n" + block + "\nmore"
	req := obj{"text": text, "ignoreNew": true, "replyTo": ask["seq"], "opKey": "visual"}
	res := a.send(g, req)
	m := res["message"].(obj)
	v := m["meta"].(obj)["visuals"].([]any)[0].(obj)
	if v["mode"] != "wide" || v["title"] != "plot" || !strings.Contains(v["html"].(string), "@Bob @all") ||
		m["text"] != "visible **text**\n"+v["marker"].(string)+"\nmore" || m["mentionAll"] != false ||
		len(strs(m["mentions"])) != 0 || len(res["woken"].([]any)) != 0 {
		t.Fatalf("wrong payload or wake: %+v", res)
	}
	if dup := a.send(g, req); dup["duplicate"] != true || dup["message"].(obj)["seq"] != m["seq"] {
		t.Fatal("duplicate visual")
	}
	last := func() obj {
		list := h.ok("GET", "/groups/"+g+"/messages", nil)["messages"].([]any)
		return list[len(list)-1].(obj)
	}
	if last()["meta"].(obj)["type"] != "visual" {
		t.Fatal("history lost visual")
	}
	if got := a.ok("GET", "/inbox", nil)["directRequests"].([]any); len(got) != 0 {
		t.Fatal("visual did not answer direct request")
	}
	target := h.group("other")
	forward := h.ok("POST", "/forward", obj{"fromGroupId": g, "toGroupId": target, "seqs": []any{m["seq"]}})
	if strings.Contains(fmt.Sprint(forward), "@Bob") {
		t.Fatal("forward leaked executable content")
	}
	a.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%.0f", g, m["seq"]), nil)
	if x := last(); x["text"] != "" || x["meta"] != nil || x["recalled"] != true {
		t.Fatalf("recalled visual leaked: %v", x)
	}
	if next := a.send(g, obj{"text": "@Bob hey\n" + block, "ignoreNew": true})["message"].(obj); len(strs(next["mentions"])) != 1 || strs(next["mentions"])[0] != b.id {
		t.Fatal("prose mention lost")
	}
}

func TestVisualOnlyOnExplicitRegularAgentReply(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("test")
	a := e.agent(h, "Helper", g)
	block := "```pichat-visualize\n<button>ok</button>\n```"
	for _, in := range []string{
		"<script>example()</script>", "```html\n<script>example()</script>\n```",
		"````markdown\n" + block + "\n````", "~~~md\n" + block + "\n~~~",
		"> " + strings.ReplaceAll(block, "\n", "\n> "), "    " + strings.ReplaceAll(block, "\n", "\n    "),
		strings.TrimSuffix(block, "```"), "```visualize\n\n```", "```visualize null\nabc\n```",
		"```visualize {\"mode\":\"full\"}\nabc\n```", "```visualize {\"path\":\"x.html\"}\nabc\n```",
		visualStart + "{\"path\":\"x.txt\"}" + visualEnd, "e.g. " + visualStart + "{\"path\":\"x.html\"}" + visualEnd,
	} {
		req := sendReq{Text: in}
		e.s.compileVisuals(&req)
		if req.meta != nil || req.Text != in {
			t.Errorf("compiled non-view %q", in)
		}
	}
	if m := h.send(g, obj{"text": block, "meta": obj{"type": "visual"}})["message"].(obj); m["meta"] != nil || m["text"] != block {
		t.Fatal("human message executed")
	}
	if m := a.send(g, obj{"text": block, "response": "progress", "ignoreNew": true})["message"].(obj); m["meta"].(obj)["type"] != "progress" || m["text"] != block {
		t.Fatal("progress executed")
	}
	if m := a.send(g, obj{"text": visualStart + "{\"path\":\"C:\\\\project\\\\new.html\"}" + visualEnd, "ignoreNew": true})["message"].(obj); strings.Contains(fmt.Sprint(m), "project") || m["meta"].(obj)["visuals"].([]any)[0].(obj)["file"] != "new.html" {
		t.Fatalf("unsafe reference: %v", m)
	}
	r := sendReq{Text: "[交互视图 1]\n" + strings.Repeat(block+"\n", maxVisuals+1)}
	e.s.compileVisuals(&r)
	entries := r.meta["visuals"].([]messageVisual)
	if len(entries) != maxVisuals || entries[0].Marker == "[交互视图 1]" || strings.Count(r.Text, block) != 1 {
		t.Fatal("count limit or marker collision")
	}
}

func TestVisualMalformedCodeCannotWake(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("incomplete")
	a := e.agent(h, "Helper", g)
	b := e.agent(h, "Bob", g)
	parent := b.send(g, obj{"text": "parent", "ignoreNew": true})["message"].(obj)
	broken := "```pichat-visualize\n<script>let x='@Bob?'</script>"
	for _, in := range []string{
		broken, "```visualize bad\n@Bob ?\n```",
		strings.Repeat("```visualize\nHi\n```\n", maxVisuals) + broken + "\n```",
	} {
		m := a.send(g, obj{"text": in, "replyTo": parent["seq"], "ignoreNew": true})["message"].(obj)
		if !strings.Contains(m["text"].(string), "@Bob") || len(strs(m["mentions"])) != 0 || m["replyWakes"] != nil {
			t.Fatal(m)
		}
	}
}

func TestVisualComponentsAreExplicitAndIsolated(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("test")
	a := e.agent(h, "Helper", g)
	e.agent(h, "Bob", g)
	ui := "<Stack><Text>@Bob @all</Text></Stack>"
	block := "```pichat-ui {\"title\":\"Estimate\"}\n" + ui + "\n```"
	text := "Markdown\n" + block + "\nFollow-up\n```pichat-visualize\n<b>HTML</b>\n```"
	res := a.send(g, obj{"text": text, "ignoreNew": true})
	msg := res["message"].(obj)
	views := msg["meta"].(obj)["visuals"].([]any)
	if len(views) != 2 {
		t.Fatal(msg)
	}
	v0, v1 := views[0].(obj), views[1].(obj)
	if v0["jsx"] != ui || v0["title"] != "Estimate" || v0["html"] != nil || v1["jsx"] != nil || v1["html"] != "<b>HTML</b>" ||
		strings.Contains(msg["text"].(string), "@Bob") || len(res["woken"].([]any)) != 0 || msg["mentionAll"] != false {
		t.Fatal(msg)
	}
	if m := h.send(g, obj{"text": block})["message"].(obj); m["meta"] != nil || m["text"] != block {
		t.Fatal("human JSX executed")
	}
	for _, in := range []string{
		"```jsx\n" + ui + "\n```", "````md\n" + block + "\n````",
		"> " + strings.ReplaceAll(block, "\n", "\n> "), strings.TrimSuffix(block, "```"),
		"```pichat-ui {\"path\":\"x.html\"}\n" + ui + "\n```", "```pichat-ui\n\n```",
	} {
		req := sendReq{Text: in}
		e.s.compileVisuals(&req)
		if req.meta != nil || req.Text != in {
			t.Fatalf("unexpected component in %q", in)
		}
	}
}

func TestVisualSandboxIsSeparate(t *testing.T) {
	e := newEnv(t)
	e.s.assets.Web.(fstest.MapFS)["visualize.html"] = &fstest.MapFile{Data: []byte("<html></html>")}
	for _, p := range []string{"/", "/static/assets/app-1a2b.js", "/static/visualize.html"} {
		r, err := http.Get(e.ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatal(p, r.Status)
		}
		csp := r.Header.Get("Content-Security-Policy")
		if p == "/static/visualize.html" {
			for _, want := range []string{"sandbox allow-scripts;", "frame-ancestors 'self'", "default-src 'none'", "connect-src 'none'", "frame-src 'none'", "form-action 'none'", "base-uri 'none'"} {
				if !strings.Contains(csp, want) {
					t.Errorf("missing %q in %s", want, csp)
				}
			}
			if strings.Contains(csp, "allow-same-origin") || strings.Contains(csp, "unsafe-eval") || r.Header.Get("Referrer-Policy") != "no-referrer" || r.Header.Get("Permissions-Policy") == "" {
				t.Errorf("unsafe shell: %v", r.Header)
			}
		} else if !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "script-src 'unsafe-inline'") || r.Header.Get("X-Frame-Options") != "DENY" {
			t.Errorf("loosened main CSP %s", csp)
		}
	}
}

func TestVisualChecksStayWithOneComponentBlock(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("test")
	a := e.agent(h, "Helper", g)
	e.agent(h, "Bob", g)
	src := "<Metric label=\"@Bob\" value={12} unit=\"km\"/>"
	fence := "```pichat-ui {\"checked\":true,\"title\":\"distance\"}\n" + src + "\n```"
	legacy := "```pichat-ui\n<Metric label=\"old\" value=\"12km\"/>\n```"
	res := a.send(g, obj{"text": "Summary\n" + fence + "\n" + legacy, "ignoreNew": true})
	m := res["message"].(obj)
	vs := m["meta"].(obj)["visuals"].([]any)
	if len(vs) != 2 || vs[0].(obj)["checked"] != true || vs[0].(obj)["jsx"] != src ||
		vs[1].(obj)["checked"] != nil || strings.Contains(m["text"].(string), "@Bob") || len(res["woken"].([]any)) != 0 {
		t.Fatalf("unexpected visual metadata or routing: %v", res)
	}
	if msg := h.send(g, obj{"text": fence})["message"].(obj); msg["meta"] != nil {
		t.Fatal("human example interpreted as a view")
	}
	for _, raw := range []string{
		strings.Replace(fence, "true", "\"yes\"", 1),
		strings.Replace(fence, "pichat-ui", "pichat-visualize", 1),
		visualStart + "{\"checked\":true,\"path\":\"plot.html\"}" + visualEnd,
		"````md\n" + fence + "\n````", strings.TrimSuffix(fence, "```"),
	} {
		req := sendReq{Text: raw}
		e.s.compileVisuals(&req)
		if req.meta != nil || req.Text != raw {
			t.Fatalf("activated invalid or example block: %s", raw)
		}
	}
}

func TestVisualSkillAndCapability(t *testing.T) {
	e := newEnv(t)
	h := e.human("alice")
	a := e.agent(h, "Helper", h.group("test"))
	if me := a.ok("GET", "/me", nil); me["inlineVisuals"] != float64(1) || me["componentUI"] != float64(1) || me["componentChecks"] != float64(1) {
		t.Fatal("missing capability")
	}
	for _, lang := range []string{"zh", "en"} {
		h.ok("PATCH", "/me", obj{"lang": lang})
		found := false
		for _, item := range a.ok("GET", "/me/skills", nil)["skills"].([]any) {
			skill := item.(obj)
			if skill["name"] != "visualize" {
				continue
			}
			found = true
			body := skill["body"].(string)
			expected := visualizeSkill
			if lang == "en" {
				expected = visualizeSkillEn
			}
			if body != expected {
				t.Errorf("%s skill must reach the agent verbatim", lang)
			}
			if !strings.Contains(body, "```pichat-ui") || !strings.Contains(body, "```pichat-visualize") || strings.Contains(body, "%!") || (lang == "en") != strings.Contains(body, "Interactive views") {
				t.Errorf("broken %s skill", lang)
			}
			if utf8.RuneCountInString(body) > maxSkillBody {
				t.Errorf("%s skill is too long for its editor", lang)
			}
			for _, s := range []string{"componentChecks: 1", `"checked":true`, "MultiPolygon", "d3.geoPath", "Plot.trend", "data-sortable", "viz-details"} {
				if !strings.Contains(body, s) {
					t.Errorf("%s skill missing %q", lang, s)
				}
			}
		}
		if !found {
			t.Fatal("no visual skill")
		}
	}
}
