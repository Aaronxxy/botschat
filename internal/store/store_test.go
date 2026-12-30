package store

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMigrateFromV1 builds a database with only the first migration (the schema
// shipped before message provenance / agent runtime), fills it, and opens it with
// the current code: data must survive and the new columns must exist.
func TestMigrateFromV1(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pichat.db")
	old, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{migrations[0], `PRAGMA user_version=1`,
		`INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u_a','human','alice','Alice',1)`,
		`INSERT INTO principals(id,kind,name,display_name,owner_id,platform,created_at) VALUES('a_c','agent','CC','CC','u_a','claude_code',1)`,
		`INSERT INTO groups(id,kind,name,owner_id,last_seq,created_at) VALUES('g_1','group','g','u_a',1,1)`,
		`INSERT INTO members(group_id,principal_id,nick,role,joined_at) VALUES('g_1','u_a','Alice','owner',1),('g_1','a_c','CC','member',1)`,
		`INSERT INTO messages(group_id,seq,author_id,kind,body,created_at) VALUES('g_1',1,'a_c','text','hello',1)`,
		`INSERT INTO tokens(hash,principal_id,kind,created_at) VALUES(x'01','a_c','agent',1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	old.Close()

	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v int
	db.R.QueryRow(`PRAGMA user_version`).Scan(&v)
	if v != len(migrations) {
		t.Fatalf("user_version %d", v)
	}
	var body string
	var via sql.NullString
	if err := db.R.QueryRow(`SELECT body,via FROM messages WHERE group_id='g_1' AND seq=1`).Scan(&body, &via); err != nil || body != "hello" || via.Valid {
		t.Fatalf("message: %q %v %v", body, via, err)
	}
	var state, sess sql.NullString
	if err := db.R.QueryRow(`SELECT runtime_state,main_session FROM principals WHERE id='a_c'`).Scan(&state, &sess); err != nil || state.Valid || sess.Valid {
		t.Fatalf("principal: %v %v %v", state, sess, err)
	}
	var notice sql.NullString
	if err := db.R.QueryRow(`SELECT runtime_notice FROM principals WHERE id='a_c'`).Scan(&notice); err != nil || notice.Valid {
		t.Fatalf("notice: %v %v", notice, err)
	}
	var n int
	db.R.QueryRow(`SELECT COUNT(*) FROM tokens WHERE run_session IS NULL`).Scan(&n)
	if n != 1 {
		t.Fatalf("tokens %d", n)
	}
	if _, err := db.W.Exec(`INSERT INTO agent_sessions(agent_id,session,host,started_at) VALUES('a_c','s1','h',2)`); err != nil {
		t.Fatal(err)
	}
	// Migration 6: agent group names, keyed per owner.
	if _, err := db.W.Exec(`INSERT INTO agent_group_names(owner_id,key,name,updated_at) VALUES('u_a','host:box','办公室',3)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(`INSERT INTO agent_group_names(owner_id,key,name,updated_at) VALUES('u_a','host:box','x',4)`); err == nil {
		t.Fatal("duplicate (owner,key) accepted")
	}
	var dirs sql.NullString
	if err := db.R.QueryRow(`SELECT runtime_dirs FROM principals WHERE id='a_c'`).Scan(&dirs); err != nil || dirs.Valid {
		t.Fatalf("runtime_dirs: %v %v", dirs, err)
	}
	// Migration 9: tasks, with status checked and rows cascading with their group.
	if _, err := db.W.Exec(`INSERT INTO tasks(id,group_id,title,status,assignee_id,source_seq,created_by,created_at,updated_by,updated_at)
		VALUES('t_1','g_1','修 bug','doing','a_c',1,'u_a',5,'u_a',5)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(`INSERT INTO tasks(id,group_id,title,status,created_by,created_at,updated_by,updated_at) VALUES('t_2','g_1','x','later','u_a',5,'u_a',5)`); err == nil {
		t.Fatal("bad status accepted")
	}
	if _, err := db.W.Exec(`INSERT INTO tasks(id,group_id,title,created_by,created_at,updated_by,updated_at) VALUES('t_3','g_nope','x','u_a',5,'u_a',5)`); err == nil {
		t.Fatal("task in a missing group accepted")
	}
	// Re-opening is a no-op.
	db.Close()
	db2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db2.R.QueryRow(`SELECT name FROM agent_group_names WHERE owner_id='u_a'`).Scan(&name); err != nil || name != "办公室" {
		t.Fatalf("group name after reopen: %q %v", name, err)
	}
	var title string
	if err := db2.R.QueryRow(`SELECT title FROM tasks WHERE id='t_1'`).Scan(&title); err != nil || title != "修 bug" {
		t.Fatalf("task after reopen: %q %v", title, err)
	}
	if _, err := db2.W.Exec(`DELETE FROM groups WHERE id='g_1'`); err != nil {
		t.Fatal(err)
	}
	var n2 int
	db2.R.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&n2)
	if n2 != 0 {
		t.Fatalf("tasks not cascaded: %d", n2)
	}
	db2.Close()
}

// TestMigrateFromV8 opens a v0.3.1 database (migrations 1-8) with data: migration 9 adds tasks
// and leaves everything else as it was.
func TestMigrateFromV8(t *testing.T) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", dsn(filepath.Join(dir, "pichat.db")))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := old.Exec(migrations[i]); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
	}
	for _, q := range []string{`PRAGMA user_version=8`,
		`INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u_a','human','alice','Alice',1)`,
		`INSERT INTO groups(id,kind,name,owner_id,last_seq,created_at,hop_limit) VALUES('g_1','group','g','u_a',1,1,9)`,
		`INSERT INTO members(group_id,principal_id,nick,role,joined_at) VALUES('g_1','u_a','Alice','owner',1)`,
		`INSERT INTO messages(group_id,seq,author_id,kind,body,created_at) VALUES('g_1',1,'u_a','text','hello',1)`,
		`INSERT INTO tool_settings(key,value,updated_at) VALUES('builtin.web_fetch','off',1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	old.Close()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v, hop int
	var body, setting string
	db.R.QueryRow(`PRAGMA user_version`).Scan(&v)
	db.R.QueryRow(`SELECT hop_limit FROM groups WHERE id='g_1'`).Scan(&hop)
	db.R.QueryRow(`SELECT body FROM messages WHERE seq=1`).Scan(&body)
	db.R.QueryRow(`SELECT value FROM tool_settings WHERE key='builtin.web_fetch'`).Scan(&setting)
	if v != len(migrations) || hop != 9 || body != "hello" || setting != "off" {
		t.Fatalf("after migrate: v=%d hop=%d body=%q setting=%q", v, hop, body, setting)
	}
	var n int
	if err := db.R.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tasks: %d %v", n, err)
	}
}

// TestMigrateFromV9 opens a v0.3.2 database (migrations 1-9) with group limits set: migration 10
// adds the per-agent budget and rules columns (NULL) and keeps the existing values.
func TestMigrateFromV9(t *testing.T) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", dsn(filepath.Join(dir, "pichat.db")))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 9; i++ {
		if _, err := old.Exec(migrations[i]); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
	}
	for _, q := range []string{`PRAGMA user_version=9`,
		`INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u_a','human','alice','Alice',1)`,
		`INSERT INTO groups(id,kind,name,owner_id,last_seq,created_at,hop_limit,agent_wakes_per_hour) VALUES('g_1','group','g','u_a',1,1,12,90)`,
		`INSERT INTO messages(group_id,seq,author_id,kind,body,created_at) VALUES('g_1',1,'u_a','text','hello',1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	old.Close()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v, hop, wakes int
	var perAgent sql.NullInt64
	var rules sql.NullString
	var body string
	db.R.QueryRow(`PRAGMA user_version`).Scan(&v)
	if err := db.R.QueryRow(`SELECT hop_limit,agent_wakes_per_hour,agent_wakes_per_agent_hour,rules FROM groups WHERE id='g_1'`).Scan(&hop, &wakes, &perAgent, &rules); err != nil {
		t.Fatal(err)
	}
	db.R.QueryRow(`SELECT body FROM messages WHERE seq=1`).Scan(&body)
	if v != len(migrations) || hop != 12 || wakes != 90 || perAgent.Valid || rules.Valid || body != "hello" {
		t.Fatalf("after migrate: v=%d hop=%d wakes=%d perAgent=%v rules=%v body=%q", v, hop, wakes, perAgent, rules, body)
	}
}

// v1.6.6 could not distinguish selecting approval from typing the same text.
// Preserve the records without converting any historical reply to authority.
func TestMigrateTaskChecksFromV36(t *testing.T)       { checkTaskMigration(t, 36) }
func TestMigrateTaskDependenciesFromV48(t *testing.T) { checkTaskMigration(t, 48) }

func TestMigrateDecisionDetailsFromV53(t *testing.T) { checkTaskMigration(t, 53) }

func checkTaskMigration(t *testing.T, version int) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", dsn(filepath.Join(dir, "pichat.db")))
	if err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations[:version] {
		if _, err := old.Exec(migration); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec("PRAGMA user_version=" + strconv.Itoa(version)); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`
		INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u','human','me','Me',1);
		INSERT INTO principals(id,kind,name,display_name,created_at,owner_id,platform) VALUES('a','agent','bot','Bot',1,'u','claude_code');
		INSERT INTO groups(id,kind,name,owner_id,created_at) VALUES('g','group','test','u',1);
		INSERT INTO tasks(id,group_id,title,created_by,created_at,updated_by,updated_at,risk) VALUES('t','g','release','a',1,'a',1,'high');
		INSERT INTO decisions(id,group_id,seq,agent_id,ask_to,question,options,created_at,status,answered_by,answer,task_id)
		VALUES('d','g',1,'a','u','go?','["yes","no"]',1,'answered','u','yes','t');
		INSERT INTO alarms(id,group_id,agent_id,fire_at,commander,created_at,note) VALUES('al','g','a',100,1,1,'check');
	`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var ok bool
	if err := db.R.QueryRow(`SELECT t.title='release' AND t.scope_version=1 AND t.depends_on IS NULL AND t.review_of='' AND t.rework_of='' AND t.block_count=0 AND t.blocked_by='' AND d.task_approval IS NULL AND d.answer='yes' AND d.details IS NULL AND d.answer_option IS NULL
		AND a.task_id IS NULL AND a.note='check' AND a.commander=1 FROM tasks t JOIN decisions d ON d.task_id=t.id JOIN alarms a ON a.group_id=t.group_id`).Scan(&ok); err != nil || !ok {
		t.Fatalf("migration: %v, %v", ok, err)
	}
}

func TestGoalCheckMigration(t *testing.T) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", dsn(filepath.Join(dir, "pichat.db")))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range migrations[:50] {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec(`
	PRAGMA user_version=50;
	INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u','human','me','Me',1);
	INSERT INTO principals(id,kind,name,display_name,created_at,owner_id,platform) VALUES('a','agent','bot','Bot',1,'u','claude_code');
	INSERT INTO groups(id,kind,name,owner_id,created_at) VALUES('g','group','test','u',1);
	INSERT INTO tasks(id,group_id,title,created_by,created_at,updated_by,updated_at,goal,review_of,rework_of) VALUES
	  ('t','g','release','u',1,'u',1,'book','',''),
	  ('t2','g','check','a',2,'a',2,'check','t',''),
	  ('t3','g','fix','a',3,'a',3,'fix','','t2'),
	  ('t4','g','routine','a',4,'a',4,'','','');
	INSERT INTO alarms(id,group_id,agent_id,task_id,fire_at,commander,created_at)
	   SELECT 'al'||id,'g','a',id,100,1,9 FROM tasks;
	UPDATE tasks SET goal='one-off' WHERE id='t4';
	UPDATE tasks SET status='doing',progress='proof',progress_at=95000000 WHERE id IN ('t','t2');
	INSERT INTO task_events(task_id,group_id,kind,actor_id,detail,at)
	   SELECT id,'g','progress','u','draft',50 FROM tasks WHERE id IN ('t','t2');
	INSERT INTO task_events(task_id,group_id,kind,actor_id,detail,at)
	   SELECT id,'g','progress','u','proof',95000000 FROM tasks WHERE id IN ('t','t2');
	`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var ok bool
	err = db.R.QueryRow(`SELECT (SELECT count(*) FROM task_checkpoints)=1
	 AND (SELECT count(*) FROM alarms)=4
	 AND EXISTS(SELECT 1 FROM task_checkpoints WHERE task_id='t' AND group_id='g' AND changed_at=95000000 AND tracking='active' AND tracking_at=0)
	 AND EXISTS(SELECT 1 FROM task_parents WHERE task_id='t2' AND parent_id='t' AND relation='reviewOf')
	 AND EXISTS(SELECT 1 FROM task_parents WHERE task_id='t3' AND parent_id='t2' AND relation='reworkOf')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func TestPrivateMemoryMigrationFrom64(t *testing.T) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", dsn(filepath.Join(dir, "pichat.db")))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range migrations[:64] {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec(`PRAGMA user_version=64;
		INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u','human','owner','Owner',1);
		INSERT INTO principals(id,kind,name,display_name,owner_id,platform,created_at) VALUES
		 ('a','agent','first','First','u','claude_code',1),
		 ('b','agent','second','Second','u','claude_code',1);`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO bot_memories(id,agent_id,content,source,created_at,updated_at) VALUES
	 ('m1','a','交接：do not use','owner',1,1),
	 ('m2','a','Hand-off: stale','agent',2,8),
	 ('m3','a','交接：latest','agent',3,3),
	 ('m4','a','legacy project detail','agent',4,4),
	 ('m5','a','偏好：简明','agent',5,5),
	 ('m6','b','Hand-off: another task','agent',6,6),
	 ('m7','b','原项目已停办','agent',7,7)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var purposes string
	if err := db.R.QueryRow(`SELECT group_concat(purpose,',') FROM (SELECT purpose FROM bot_memories ORDER BY id)`).Scan(&purposes); err != nil || purposes != "owner,retired,handoff,archive,preference,handoff,review" {
		t.Fatal(purposes, err)
	}
	var count int
	if err := db.R.QueryRow("SELECT count(*) FROM project_memories").Scan(&count); err != nil || count != 0 {
		t.Fatal("private notes were shared", count, err)
	}
}

func TestOldTidyScheduleUpgradesWithoutTouchingCustomPrompt(t *testing.T) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", dsn(filepath.Join(dir, "pichat.db")))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range migrations[:59] {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	legacy := `每晚整理你在 pichat 的长期记忆（只管群里的事；你自己平台上的记忆不归这里管）：
1. 回顾今天你所在的群和工作区里发生的事：可以用 search_messages 按群查（群 id 用 api GET /groups 看）。
2. 把新定下的规矩、决定和原因、owner 和群里人的偏好、踩过的坑，用 memory_write 各记成一条。
3. 用 memory_list 看全部记忆：重复的合并成一条（先写新的，再用 memory_forget 删旧的），过时或记错的删掉。
4. 最后写一条交接记忆（memory_write，以「交接：」开头）：手上在做什么、做到哪一步、下一步是什么、要注意什么。做完这次整理后会换成新会话，明天靠这条接上。
5. 做完只回复一句：新记了几条、合并了几条、删了几条；什么都没变就输出 [SILENT]。`
	legacyEnglish := `Every night, tidy your long-term memory in pichat (only about what happens in groups; memory on your own platform is not managed here):
1. Look back at what happened today in your groups and workspace: you can use search_messages per group (see group ids with api GET /groups).
2. Save each new rule, decision and its reason, preference of the owner and group members, and pitfall you hit as one entry with memory_write.
3. Look at all memories with memory_list: merge duplicates into one (write the new one first, then delete the old ones with memory_forget), and delete outdated or wrong ones.
4. Finally write a hand-off memory (memory_write, starting with "Hand-off:"): what you are working on, how far you got, what comes next, and what to watch out for. After this tidy a new session starts, and tomorrow picks up from this entry.
5. When done, reply with one sentence only: how many entries were added, merged and deleted; if nothing changed, output [SILENT].`
	if _, err := old.Exec(`PRAGMA user_version=59;
		INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u','human','me','Me',1),('a','agent','bot','Bot',1);
		INSERT INTO groups(id,kind,name,owner_id,created_at) VALUES('g','group','Project','u',1);
		INSERT INTO agent_schedules(id,agent_id,group_id,name,prompt,at_hhmm,enabled,next_at,created_at) VALUES
		  ('old','a','g','整理记忆',?,'02:00',1,1,1),
		  ('old-en','a','g','Tidy memory',?,'02:00',1,1,1),
		  ('custom','a','g','自定义整理','keep this','02:00',1,1,1);
	`, legacy, legacyEnglish); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var upgraded, custom string
	if err := db.R.QueryRow(`SELECT prompt FROM agent_schedules WHERE id='old'`).Scan(&upgraded); err != nil || !strings.HasPrefix(upgraded, "每晚整理你的 Agent 长期记忆") || !strings.Contains(upgraded, "「交接：」") {
		t.Fatalf("upgraded prompt: %q %v", upgraded, err)
	}
	if err := db.R.QueryRow(`SELECT prompt FROM agent_schedules WHERE id='old-en'`).Scan(&upgraded); err != nil || !strings.HasPrefix(upgraded, "Every night, tidy your Agent memory") || !strings.Contains(upgraded, "\"Hand-off:\"") {
		t.Fatalf("upgraded English prompt: %q %v", upgraded, err)
	}
	if err := db.R.QueryRow(`SELECT prompt FROM agent_schedules WHERE id='custom'`).Scan(&custom); err != nil || custom != "keep this" {
		t.Fatalf("custom prompt: %q %v", custom, err)
	}

	// A database already at migration 60 gets the handoff correction too.
	noHandoff := `每晚整理你的 Agent 长期记忆（只整理个人偏好；项目共享记忆由各项目群的 agent 单独维护）：
1. 用 memory_list 看一遍：合并重复项，删除过时或记错的内容，清掉进度和临时交接。
2. 只新记与你本人长期相关的稳定偏好、角色约定和做事方式，用 memory_write，一条一件事。
3. 不要把项目事实、决定、约束、路径或群内约定写进 Agent 记忆；发现已有这类内容时，本私聊不要复制、猜群或删除，交给对应项目群正常运行时查重转存，写入成功后再用 memory_forget 删除。
4. 合并时先写新的，再删旧的。做完只回复一句新增、合并、删除几条；什么都没变就输出 [SILENT]。`
	if _, err := db.W.Exec(`UPDATE agent_schedules SET prompt=? WHERE id='old'`, noHandoff); err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(migrations[60]); err != nil {
		t.Fatal(err)
	}
	if err := db.R.QueryRow(`SELECT prompt FROM agent_schedules WHERE id='old'`).Scan(&upgraded); err != nil || !strings.Contains(upgraded, "「交接：」") {
		t.Fatalf("v60 handoff correction: %q %v", upgraded, err)
	}
}
