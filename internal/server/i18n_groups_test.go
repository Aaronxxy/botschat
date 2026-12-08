package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

// v1.4.0: an API error is English for X-Pichat-Lang: en and for a user whose lang is en;
// a member-added system message follows the instance language.
func TestGroupsTextEnglish(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")

	// Chinese by default.
	if r := alice.do("GET", "/groups/g_nope", nil); r.body["error"].(map[string]any)["message"] != "群不存在或你不是成员" {
		t.Fatalf("zh error: %s", r.raw)
	}

	// Header, before login.
	r := e.anon().do("GET", "/me", nil)
	if r.body["error"].(map[string]any)["message"] != "未登录或 token 无效" {
		t.Fatalf("anon zh: %s", r.raw)
	}
	req, _ := http.NewRequest("GET", e.ts.URL+"/api/v1/me", nil)
	req.Header.Set("X-Pichat-Lang", "en")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct{ Error struct{ Message string } }
	json.NewDecoder(res.Body).Decode(&body)
	res.Body.Close()
	if res.StatusCode != 401 || body.Error.Message != "Not logged in or the token is invalid" {
		t.Fatalf("header en: %d %q", res.StatusCode, body.Error.Message)
	}

	// The user's own language.
	if _, err := e.s.db.W.Exec(`UPDATE principals SET lang='en' WHERE id=?`, alice.id); err != nil {
		t.Fatal(err)
	}
	if r := alice.do("GET", "/groups/g_nope", nil); r.body["error"].(map[string]any)["message"] != "The group does not exist or you are not a member" {
		t.Fatalf("user en: %s", r.raw)
	}
	if r := alice.do("PATCH", "/groups/"+gid, map[string]any{"name": ""}); r.body["error"].(map[string]any)["message"] != "Group name must be 1 to 64 characters" {
		t.Fatalf("user en checkName: %s", r.raw)
	}

	// System messages in the instance language.
	bob, carol := e.human("bob"), e.human("carol")
	alice.ok("POST", "/groups/"+gid+"/members", map[string]any{"userId": bob.id})
	if n := countSystem(t, alice, gid, "alice 把 bob 拉进了群"); n != 1 {
		t.Fatalf("zh member added: %d", n)
	}
	alice.ok("PUT", "/admin/lang", map[string]any{"lang": "en"})
	alice.ok("POST", "/groups/"+gid+"/members", map[string]any{"userId": carol.id})
	if n := countSystem(t, alice, gid, "alice added carol to the group"); n != 1 {
		t.Fatalf("en member added: %d", n)
	}
	e.agent(alice, "Zed", gid)
	if n := countSystem(t, alice, gid, "Zed joined the group"); n != 1 {
		t.Fatalf("en joined: %d", n)
	}
}
