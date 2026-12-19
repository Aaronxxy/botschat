package server

import (
	"fmt"
	"testing"
)

// After a run token is issued, any later substantive @ from the owner pins a
// newer direction and stops the old execution at decision points. Attachments
// belong to the same conversation turn as an ordinary reply, so an upload or a
// send with files must not be the place that dead-ends: a staged file left
// behind is cleaned up after 24 hours. Task writes keep the original stop.
func TestAttachmentPathsIgnoreStaleRunDirection(t *testing.T) {
	e := newEnv(t)
	u := e.human("owner")
	v := e.human("teammate")
	g := u.group("project", v)
	a := e.agent(u, "Worker", g)
	seq := u.send(g, obj{"text": "@Worker start job A"})["message"].(obj)["seq"]
	r := a.ok("POST", "/run-tokens", obj{"groupId": g, "fromSeq": seq, "untilSeq": seq, "executionId": "probe_0123456789"})
	if r["commander"] != true {
		t.Fatal("need commander", r)
	}
	c := &client{e: e, hc: a.hc, token: r["token"].(string), id: a.id}
	data := []byte("a,b\r\n1,2\r\n")
	sum := fileHash(data)

	// v1.11.1 checked the run direction on the upload path and again on the
	// send path, so an upload begun before the change could not be completed
	// and no file could be posted afterwards.
	begin := func(name string) resp {
		return c.do("POST", "/groups/"+g+"/file-uploads", obj{"name": name, "size": len(data), "sha256": sum})
	}
	first := begin("a.csv")
	if first.status != 200 {
		t.Fatalf("begin upload: %d %s", first.status, first.raw)
	}
	id := first.body["uploadId"].(string)
	u.send(g, obj{"text": "@Worker please also check the margin"})
	done := c.chunk(id, 0, data, sum, 200)
	fid := done["fileId"].(string)
	resumed := begin("a.csv")
	if resumed.body["offset"] != float64(len(data)) || resumed.body["fileId"] != fid {
		t.Fatalf("resume lookup: %v", resumed.body)
	}
	if r := c.do("POST", "/groups/"+g+"/messages", obj{"files": []string{fid}, "replyTo": seq, "text": "numbers", "ignoreNew": true}); r.status != 200 {
		t.Fatalf("send with attachment: %d %s", r.status, r.raw)
	}
	if r := c.do("POST", "/groups/"+g+"/messages", obj{"files": []string{fid}, "fileTaskId": "", "replyTo": seq, "text": "again", "ignoreNew": true}); r.status != 400 {
		t.Fatalf("reusing a posted attachment should fail validation: %d %s", r.status, r.raw)
	}
	// The direction rule still applies to task writes made after the change.
	tasks := "/groups/" + g + "/tasks"
	if r := c.do("POST", tasks, obj{"dependsOn": []string{}, "title": "B"}); r.errCode() != "direction_changed" {
		t.Fatalf("task create after change: %d %s", r.status, r.raw)
	}
	// A fresh token from the new direction uploads and sends as before.
	seq2 := u.send(g, obj{"text": "@Worker continue with the numbers"})["message"].(obj)["seq"]
	r2 := a.ok("POST", "/run-tokens", obj{"groupId": g, "fromSeq": seq2, "untilSeq": seq2, "executionId": "probe_fedcba9876"})
	if r2["commander"] != true {
		t.Fatal("need commander", r2)
	}
	c2 := &client{e: e, hc: a.hc, token: r2["token"].(string), id: a.id}
	x := c2.do("POST", "/groups/"+g+"/file-uploads", obj{"name": "b.csv", "size": len(data), "sha256": sum})
	if x.status != 200 {
		t.Fatalf("fresh token upload: %d %s", x.status, x.raw)
	}
	y := c2.chunk(x.body["uploadId"].(string), 0, data, sum, 200)
	if r := c2.do("POST", "/groups/"+g+"/messages", obj{"files": []string{fmt.Sprint(y["fileId"])}, "replyTo": seq2, "text": "b", "ignoreNew": true}); r.status != 200 {
		t.Fatalf("fresh token send with attachment: %d %s", r.status, r.raw)
	}
}
