package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoalDisplaySharedRequest(t *testing.T) {
	e := newEnv(t)
	u, v := e.human("reader"), e.human("helper")
	g := u.group("production", v)
	a, b := e.agent(u, "Editor", g), e.agent(u, "Proof", g)
	seq := u.send(g, obj{"text": "@Editor publish the booklet, @Proof check it"})["message"].(obj)["seq"]
	first := goalTask(a, g, obj{"title": "release", "goal": "publish", "sourceSeq": seq, "checkpoint": "after proof"})
	second := goalTask(b, g, obj{"title": "corrections", "goal": "proofread", "sourceSeq": seq, "checkpoint": "before print", "assigneeId": v.id})
	// The two posts can land in the same millisecond. Make the first
	// creation unambiguous without relying on wall time or random IDs.
	if _, err := e.s.db.W.Exec("UPDATE tasks SET created_at=created_at-1 WHERE id=?", first); err != nil {
		t.Fatal(err)
	}
	rows := goalsOf(u)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	for _, item := range rows {
		r := item.(obj)
		if (r["id"] == second && r["sharedWith"] != first) || (r["id"] == first && r["sharedWith"] != nil) || r["sourceCount"] != float64(1) {
			t.Fatalf("group the two summaries without changing their task trees: %v", r)
		}
	}
	if visible := goalsOf(v); len(visible) != 1 || visible[0].(obj)["sharedWith"] != nil || strings.Contains(fmt.Sprint(visible), first) {
		t.Fatal("a request must not reveal another participant's invisible goal", visible)
	}
	d := u.ok("GET", goalsPath+"?id="+second, nil)["goals"].([]any)[0].(obj)
	if d["sharedWith"] != nil || len(d["sources"].([]any)) != 1 || d["id"] != second {
		t.Fatal("the original task must keep its own detail", d)
	}
	u.ok("PATCH", "/tasks/"+first, obj{"tracking": "paused"})
	for _, item := range goalsOf(u) {
		if item.(obj)["sharedWith"] != nil {
			t.Fatal("a paused goal cannot hide ongoing work", item)
		}
	}
}

func TestGoalDisplayCommonBrief(t *testing.T) {
	e := newEnv(t)
	u, v := e.human("owner"), e.human("member")
	left, right := u.group("west", v), u.group("east", v)
	a, b := e.agent(u, "Editor", left), e.agent(u, "Proof", right)
	body := "Publish the full atlas before the exhibition. Include every region, with an independent check before printing.\nDeliver all copies on Friday."
	add := func(bot *client, gid, heading, instructions string) string {
		seq := u.send(gid, obj{"text": heading + "\n" + instructions})["message"].(obj)["seq"]
		return goalTask(bot, gid, obj{"title": "[Atlas] edition", "goal": "print", "sourceSeq": seq, "assigneeId": v.id, "checkpoint": "proof"})
	}
	first := add(a, left, "@Editor [Atlas] prepare the book", body)
	second := add(b, right, "@Proof [Atlas] verify the book", body)
	related := add(b, right, "@Proof check the appendix", "see the other job")
	u.ok("PATCH", "/tasks/"+second, obj{"note": related})
	u.ok("PATCH", "/tasks/"+related, obj{"note": second})
	add(a, left, "@Editor [Atlas] prepare a second book", body+" Do not print.")
	add(b, right, "@Proof unrelated", body)
	if _, err := e.s.db.W.Exec("UPDATE messages SET created_at=created_at-1 WHERE group_id=? AND seq=(SELECT source_seq FROM tasks WHERE id=?)", left, first); err != nil {
		t.Fatal(err)
	}
	check := func(c *client, pair bool) {
		t.Helper()
		rows := goalsOf(c)
		if len(rows) != 5 || strings.Contains(fmt.Sprint(rows), "exhibition") {
			t.Fatal(rows)
		}
		for _, item := range rows {
			r := item.(obj)
			if (r["sharedWith"] != nil) != (pair && r["id"] == second) || r["sharedWith"] != nil && r["sharedWith"] != first {
				t.Fatal("only the matching brief may be grouped across chats", r)
			}
			if r["id"] == related && r["displayWith"] != second {
				t.Fatal("keep local follow-ups with their own work", r)
			}
		}
	}
	check(u, true)
	check(v, false)
	if _, err := e.s.db.W.Exec("UPDATE messages SET created_at=created_at-600000 WHERE group_id=?", left); err != nil {
		t.Fatal(err)
	}
	check(u, false)
}

func TestGoalDisplayPersonalTitles(t *testing.T) {
	e := newEnv(t)
	u, v := e.human("owner"), e.human("helper")
	g := u.group("publishing", v)
	a, b := e.agent(u, "Editor", g), e.agent(u, "Proof", g)
	seq := u.send(g, obj{"text": "@Editor prepare the book, @Proof check it"})["message"].(obj)["seq"]
	fields := obj{"title": "[Atlas] book", "goal": "edition", "sourceSeq": seq, "checkpoint": "proof", "assigneeId": v.id}
	id := goalTask(a, g, fields)
	goalTask(b, g, fields)
	names, err := json.Marshal(map[string]map[string]string{u.id: {id: "Summer edition"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.s.cfg.Data, "workstream-labels.json"), names, 0600); err != nil {
		t.Fatal(err)
	}
	e.s.loadGoalLabels()
	for client, want := range map[*client]string{u: "Summer edition", v: "Atlas"} {
		rows := goalsOf(client)
		if len(rows) != 2 {
			t.Fatal(rows)
		}
		for _, r := range rows {
			if r.(obj)["sharedWith"] == nil && r.(obj)["displayTitle"] != want || r.(obj)["title"] != "[Atlas] book" {
				t.Fatal("only the viewer's heading may change", r)
			}
		}
	}
}

func TestGoalDisplayMutualReferences(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	g := u.group("projects")
	a := e.agent(u, "Editor", g)
	add := func(note string) string {
		seq := u.send(g, obj{"text": "@Editor follow this"})["message"].(obj)["seq"]
		return goalTask(a, g, obj{"title": "edition", "goal": "print", "sourceSeq": seq, "note": note, "checkpoint": "proof"})
	}
	primary := add("")
	other := add("See " + primary)
	extra := add("Private text (" + primary + ")")
	check := func(pair bool) {
		t.Helper()
		rows := goalsOf(u)
		if len(rows) != 3 || strings.Contains(fmt.Sprint(rows), "Private text") {
			t.Fatal(rows)
		}
		for _, item := range rows {
			r := item.(obj)
			want := pair && r["id"] == extra
			if want != (r["displayWith"] == primary) || (!want && r["displayWith"] != nil) {
				t.Fatal("expected only the mutually referenced pair", r)
			}
		}
	}
	check(false)
	u.ok("PATCH", "/tasks/"+primary, obj{"note": extra + "more"})
	check(false)
	u.ok("PATCH", "/tasks/"+primary, obj{"note": "Also track " + extra})
	check(true)
	u.ok("PATCH", "/tasks/"+primary, obj{"note": "Also track " + extra + " and " + other})
	check(false)
	u.ok("PATCH", "/tasks/"+primary, obj{"note": ""})
	check(false)
}

func TestGoalDisplaySeparateRequests(t *testing.T) {
	e := newEnv(t)
	u, v := e.human("reader"), e.human("publisher")
	g := u.group("projects", v)
	a, b := e.agent(u, "Editor", g), e.agent(u, "Proof", g)
	add := func(sender, agent *client, text, owner string) string {
		seq := sender.send(g, obj{"text": text})["message"].(obj)["seq"]
		return goalTask(agent, g, obj{"title": "edition", "goal": "print", "sourceSeq": seq, "assigneeId": owner, "checkpoint": "proof"})
	}
	root := add(u, a, "@Editor first edition", u.id)
	for _, other := range []string{
		add(v, a, "@Editor my edition", u.id),
		add(u, b, "@Proof another edition", u.id),
		add(u, a, "@Editor new lead", v.id),
	} {
		u.ok("PATCH", "/tasks/"+root, obj{"note": other})
		u.ok("PATCH", "/tasks/"+other, obj{"note": root})
		rows := goalsOf(u)
		if len(rows) != 4 {
			t.Fatal(rows)
		}
		for _, r := range rows {
			if r.(obj)["displayWith"] != nil {
				t.Fatal("different requester, creator or owner", r)
			}
		}
	}
}
