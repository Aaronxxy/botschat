package store

// Schema migrations; the Chinese text is SQL comments, not UI. i18n-ignore: SQL
var migrations = []string{`
CREATE TABLE principals (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('human','agent')),
  name TEXT NOT NULL,                 -- 人类：登录名（唯一，小写字母数字_-，3-32）；agent：显示名
  display_name TEXT NOT NULL,
  owner_id TEXT REFERENCES principals(id),
  platform TEXT,                      -- claude_code / pi / other
  intro TEXT NOT NULL DEFAULT '',
  owner_notes TEXT NOT NULL DEFAULT '',   -- owner 写给 agent 的长期说明，<= 2000 字符
  commander_tier TEXT NOT NULL DEFAULT 'project' CHECK (commander_tier IN ('project','full')),
  is_admin INTEGER NOT NULL DEFAULT 0,
  password_hash TEXT,                 -- human，bcrypt
  disabled INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  last_seen_at INTEGER,
  deleted_at INTEGER
) STRICT;
CREATE UNIQUE INDEX ux_human_name ON principals(name) WHERE kind='human';
CREATE UNIQUE INDEX ux_agent_name ON principals(owner_id, display_name) WHERE kind='agent' AND deleted_at IS NULL;

CREATE TABLE tokens (
  hash BLOB PRIMARY KEY,
  principal_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('session','agent','run')),
  label TEXT,
  run_group TEXT,                     -- run token：限定群；'*' 表示该 agent 所在的全部群
  run_wake TEXT,                      -- run token：对应的 wake id（算 hop）
  created_at INTEGER NOT NULL,
  expires_at INTEGER,
  last_used_at INTEGER
) STRICT;

CREATE TABLE groups (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('group','dm')),
  name TEXT NOT NULL DEFAULT '',
  topic TEXT NOT NULL DEFAULT '',
  dm_key TEXT UNIQUE,
  owner_id TEXT REFERENCES principals(id),   -- 人类；dm 为 NULL
  last_seq INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE members (
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  principal_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
  nick TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner','admin','member')),
  last_read_seq INTEGER NOT NULL DEFAULT 0,
  joined_at INTEGER NOT NULL,
  PRIMARY KEY (group_id, principal_id),
  UNIQUE (group_id, nick)
) STRICT;
CREATE INDEX ix_members_p ON members(principal_id);

CREATE TABLE messages (
  id INTEGER PRIMARY KEY,
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  author_id TEXT REFERENCES principals(id),  -- system 消息为 NULL
  kind TEXT NOT NULL CHECK (kind IN ('text','system')),
  body TEXT NOT NULL,
  reply_to INTEGER,
  hop INTEGER NOT NULL DEFAULT 0,
  mention_all INTEGER NOT NULL DEFAULT 0,
  op_key TEXT,
  created_at INTEGER NOT NULL,
  recalled_at INTEGER,
  UNIQUE (group_id, seq)
) STRICT;
CREATE UNIQUE INDEX ux_opkey ON messages(group_id, author_id, op_key) WHERE op_key IS NOT NULL;

CREATE TABLE mentions (
  target_id TEXT NOT NULL,
  group_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  reason TEXT NOT NULL CHECK (reason IN ('mention','reply','dm')),
  PRIMARY KEY (target_id, group_id, seq, reason)
) STRICT, WITHOUT ROWID;

CREATE TABLE files (
  id TEXT PRIMARY KEY,
  group_id TEXT,              -- 绑定前 NULL
  seq INTEGER,
  uploader_id TEXT NOT NULL,
  name TEXT NOT NULL,
  mime TEXT NOT NULL,
  size INTEGER NOT NULL,
  sha256 TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE grants (          -- 谁能指挥某个 agent（owner 永远可以，不需要行）
  agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL,       -- 人类 id，或 '*'（该群全部人类）
  group_id TEXT NOT NULL,      -- 群 id，或 '*'（所有群；user_id='*' 时不允许 '*'）
  created_at INTEGER NOT NULL,
  PRIMARY KEY (agent_id, user_id, group_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE wake_configs (
  agent_id TEXT PRIMARY KEY REFERENCES principals(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT 'listener' CHECK (kind IN ('listener','webhook','none')),
  url TEXT NOT NULL DEFAULT '',
  secret TEXT NOT NULL DEFAULT '',     -- webhook Bearer，也用作 HMAC 密钥
  fail_streak INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE wakes (
  id TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL,
  group_id TEXT NOT NULL,
  cause_hop INTEGER NOT NULL,
  commander INTEGER NOT NULL,          -- 本次唤醒原因里有指挥者点名本 agent
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_wakes_agent ON wakes(agent_id, created_at);

CREATE TABLE invites (
  hash BLOB PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('admin','user','group','pair')),
  group_id TEXT,            -- group：所属群；pair：兑换后自动入群（可空）
  created_by TEXT,          -- pair：将来 agent 的 owner
  agent_id TEXT,            -- pair from reset-token: the existing agent
  max_uses INTEGER NOT NULL DEFAULT 1,
  uses INTEGER NOT NULL DEFAULT 0,
  expires_at INTEGER NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE events (            -- 给 SSE 续传和 inbox cursor 用，保留 7 天
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  group_id TEXT,
  type TEXT NOT NULL,
  data TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE runs (              -- listener 上报
  id INTEGER PRIMARY KEY,
  agent_id TEXT NOT NULL,
  group_id TEXT,
  ok INTEGER NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_messages_author ON messages(group_id, author_id);
CREATE INDEX ix_events_created ON events(created_at);
CREATE INDEX ix_files_unbound ON files(created_at) WHERE group_id IS NULL;
CREATE INDEX ix_tokens_p ON tokens(principal_id);
CREATE INDEX ix_runs_agent ON runs(agent_id, created_at);
`,
	// 2: message provenance (via), run token session/host/tier, agent runtime state and main-session history. i18n-ignore: SQL
	`
ALTER TABLE messages ADD COLUMN via TEXT;
ALTER TABLE tokens ADD COLUMN run_session TEXT;
ALTER TABLE tokens ADD COLUMN run_host TEXT;
ALTER TABLE tokens ADD COLUMN run_tier TEXT;
ALTER TABLE principals ADD COLUMN runtime_state TEXT;   -- idle / running / attached（listener 上报）
ALTER TABLE principals ADD COLUMN main_session TEXT;
ALTER TABLE principals ADD COLUMN runtime_host TEXT;
ALTER TABLE principals ADD COLUMN runtime_name TEXT;
ALTER TABLE principals ADD COLUMN runtime_at INTEGER;
CREATE TABLE agent_sessions (
  id INTEGER PRIMARY KEY,
  agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
  session TEXT NOT NULL,
  host TEXT,
  started_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_agent_sessions ON agent_sessions(agent_id, started_at);
`,
	// 3: listener runtime notice (external session use, fork warnings), kept until replaced or dismissed by the owner.
	`
ALTER TABLE principals ADD COLUMN runtime_notice TEXT;
ALTER TABLE principals ADD COLUMN runtime_notice_at INTEGER;
`,
	// 4: listener script version reported by the listener (JSON {sha256,version,autoUpdate}).
	`
ALTER TABLE principals ADD COLUMN runtime_listener TEXT;
`,
	// 5: listener work dirs (JSON {main,default,binds:{groupId:dir}}), shown only to the agent's owner.
	`
ALTER TABLE principals ADD COLUMN runtime_dirs TEXT;
`,
	// 6: owner's custom names for the agent groups on the agents page (machine 'host:<host>', project 'proj:<host>|<root>|<branch or worktree path>').
	`
CREATE TABLE agent_group_names (
  owner_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
  key TEXT NOT NULL,
  name TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (owner_id, key)
) STRICT;
`,
	// 7: per-group agent relay limits set by the group's owner/admins (NULL = server default).
	`
ALTER TABLE groups ADD COLUMN hop_limit INTEGER;
ALTER TABLE groups ADD COLUMN agent_wakes_per_hour INTEGER;
`,
	// 8: admin tool settings (DB values override the PICHAT_SEARCH_* env vars; secrets are AES-GCM
	// sealed with <data>/secret.key) and external MCP servers proxied on /mcp. The message search
	// index (messages_fts) is created by ensureFTS, not here, so a SQLite without trigram still opens. i18n-ignore: SQL
	`
CREATE TABLE tool_settings (
  key TEXT PRIMARY KEY,          -- builtin.<tool> ('on'/'off')，search.provider / search.url（value），search.key（secret）
  value TEXT,
  secret BLOB,                   -- store.Seal(secret.key, 明文, 'tool_settings:'+key)
  updated_at INTEGER NOT NULL
) STRICT;
CREATE TABLE mcp_servers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,     -- a-z0-9_-，<= 32；工具名前缀 <name>__
  url TEXT NOT NULL,
  header_name TEXT NOT NULL DEFAULT 'Authorization',
  secret_enc BLOB,               -- header 值，store.Seal(secret.key, 明文, 'mcp_servers:'+id)
  enabled INTEGER NOT NULL DEFAULT 1,
  tools_cache TEXT,              -- 上游 tools/list 的 JSON 数组 [{name,description,inputSchema,...}]
  last_error TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;
`,
	// 9: group tasks (v0.3.2). Deleting a group deletes its tasks; principals are never hard-deleted. i18n-ignore: SQL
	`
CREATE TABLE tasks (
  id TEXT PRIMARY KEY,                 -- t_...
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  title TEXT NOT NULL,                 -- 1-200 字，单行
  note TEXT NOT NULL DEFAULT '',       -- <= 4000 字
  status TEXT NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','doing','blocked','done')),
  assignee_id TEXT REFERENCES principals(id),   -- NULL = 未分配
  source_seq INTEGER,                  -- 来自本群哪条消息
  created_by TEXT NOT NULL REFERENCES principals(id),
  created_at INTEGER NOT NULL,
  updated_by TEXT NOT NULL REFERENCES principals(id),
  updated_at INTEGER NOT NULL,
  done_at INTEGER
) STRICT;
CREATE INDEX ix_tasks_group ON tasks(group_id, status);
CREATE INDEX ix_tasks_assignee ON tasks(assignee_id, status);
`,
	// 10: v0.3.3 relay settings. hop_limit may now be -1 (unlimited); agent_wakes_per_agent_hour caps
	// wakes OF one agent triggered by agent messages in the group (NULL = default 60); rules is the
	// group's collaboration rules shown to agents (NULL = built-in default text).
	`
ALTER TABLE groups ADD COLUMN agent_wakes_per_agent_hour INTEGER;
ALTER TABLE groups ADD COLUMN rules TEXT;
`,
	// 11: v0.4.0. messages.meta is server-written JSON for structured messages (scheduled wakes,
	// finished background jobs, decision requests); members can never set it. alarms are wakes an
	// agent scheduled for itself, jobs are long commands its listener runs in the background,
	// decisions are questions an agent asks a person with fixed options. run_max_min is the
	// per-agent run time limit the owner sets (NULL = 60).
	`
ALTER TABLE messages ADD COLUMN meta TEXT;
ALTER TABLE principals ADD COLUMN run_max_min INTEGER;
CREATE TABLE alarms (
  id TEXT PRIMARY KEY,                 -- al_...
  agent_id TEXT NOT NULL REFERENCES principals(id),
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  fire_at INTEGER NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  commander INTEGER NOT NULL,          -- set during a commander run: the wake keeps that authority
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_alarms_fire ON alarms(fire_at);
CREATE INDEX ix_alarms_agent ON alarms(agent_id);
CREATE TABLE jobs (
  id TEXT PRIMARY KEY,                 -- j_...
  agent_id TEXT NOT NULL REFERENCES principals(id),
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  label TEXT NOT NULL,
  commander INTEGER NOT NULL,
  secret_hash BLOB NOT NULL,           -- store.Hash(secret): the detached job reports back with it
  timeout_min INTEGER NOT NULL,        -- no report by started_at + timeout: marked lost
  status TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running','done','failed','lost')),
  exit_code INTEGER,
  started_at INTEGER NOT NULL,
  ended_at INTEGER
) STRICT;
CREATE INDEX ix_jobs_agent ON jobs(agent_id, status);
CREATE TABLE decisions (
  id TEXT PRIMARY KEY,                 -- d_...
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,                -- the agent's message that asks
  agent_id TEXT NOT NULL REFERENCES principals(id),
  ask_to TEXT NOT NULL REFERENCES principals(id),   -- the person who decides
  question TEXT NOT NULL,
  options TEXT NOT NULL,               -- JSON array of strings
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','answered','canceled')),
  answer TEXT,
  answered_by TEXT REFERENCES principals(id),
  answer_seq INTEGER,
  created_at INTEGER NOT NULL,
  answered_at INTEGER
) STRICT;
CREATE INDEX ix_decisions_to ON decisions(ask_to, status);
CREATE INDEX ix_decisions_group ON decisions(group_id, seq);
`,
	// 12: v0.5.0. push_subs are a person's browsers subscribed to Web Push (the VAPID key is in
	// tool_settings 'push.vapid', sealed). runs gain the token usage the listener reports. i18n-ignore: SQL
	`
CREATE TABLE push_subs (
  id TEXT PRIMARY KEY,                 -- ps_...
  user_id TEXT NOT NULL REFERENCES principals(id),
  endpoint TEXT NOT NULL UNIQUE,
  p256dh TEXT NOT NULL,
  auth TEXT NOT NULL,
  label TEXT NOT NULL DEFAULT '',      -- 浏览器/设备说明（来自 User-Agent）
  created_at INTEGER NOT NULL,
  last_ok_at INTEGER,
  fail_count INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX ix_push_user ON push_subs(user_id);
ALTER TABLE runs ADD COLUMN input_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN output_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN cache_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN cost_usd REAL NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN model TEXT NOT NULL DEFAULT '';
`,
	// 13: v0.6.0. Model and reasoning effort the owner picks on the web page for the agent's runs
	// (NULL = the listener's local config / the CLI's default).
	`
ALTER TABLE principals ADD COLUMN run_model TEXT;
ALTER TABLE principals ADD COLUMN run_effort TEXT;
`,
	// 14: v0.7.0 bots. A bot is an agent with a soul (persona, in every prompt), long-term memory kept
	// here and helpers: other agents of the same owner that work in the bot's private workspace
	// (groups.work_of = the bot) instead of in the groups. runtime_models is the model list the
	// listener reports for the web page's dropdown. i18n-ignore: SQL
	`
ALTER TABLE principals ADD COLUMN soul TEXT NOT NULL DEFAULT '';
ALTER TABLE principals ADD COLUMN runtime_models TEXT;
ALTER TABLE groups ADD COLUMN work_of TEXT REFERENCES principals(id);
CREATE UNIQUE INDEX ux_groups_work_of ON groups(work_of) WHERE work_of IS NOT NULL;
CREATE TABLE bot_helpers (
  bot_id TEXT NOT NULL REFERENCES principals(id),
  helper_id TEXT NOT NULL REFERENCES principals(id),
  created_at INTEGER NOT NULL,
  PRIMARY KEY (bot_id, helper_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE bot_memories (
  id TEXT PRIMARY KEY,                 -- mem_...
  agent_id TEXT NOT NULL REFERENCES principals(id),
  content TEXT NOT NULL,               -- 1-1000 字
  source TEXT NOT NULL CHECK (source IN ('agent','owner')),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_memories_agent ON bot_memories(agent_id, updated_at);
`,
	// 15: v0.8.0 incoming hooks: an external system (GitHub, CI, alerting, a Feishu-style bot) posts
	// events into a group at /api/v1/hooks/{id}/{token}. A hook may wake one agent of the group;
	// commander lets that agent act on the event (otherwise it only reads, restricted tier).
	`
CREATE TABLE group_hooks (
  id TEXT PRIMARY KEY,                 -- hk_...
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  token_hash BLOB NOT NULL,            -- store.Hash(token); the token is only shown once
  wake_agent TEXT REFERENCES principals(id),
  commander INTEGER NOT NULL DEFAULT 0,
  created_by TEXT NOT NULL REFERENCES principals(id),
  created_at INTEGER NOT NULL,
  last_at INTEGER,
  count INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX ix_hooks_group ON group_hooks(group_id);
`,
	// 16: v0.8.2 recurring schedules the owner sets for an agent (e.g. "every night at 02:00, tidy
	// your memory"): at_hhmm daily (server time zone) or every_min minutes; each firing posts a
	// message addressed to the agent in group_id and wakes it as a commander.
	`
CREATE TABLE agent_schedules (
  id TEXT PRIMARY KEY,                 -- sc_...
  agent_id TEXT NOT NULL REFERENCES principals(id),
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  prompt TEXT NOT NULL,
  at_hhmm TEXT,                        -- 'HH:MM' daily
  every_min INTEGER,                   -- or every N minutes (>= 30)
  enabled INTEGER NOT NULL DEFAULT 1,
  next_at INTEGER NOT NULL,
  last_at INTEGER,
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_schedules_next ON agent_schedules(enabled, next_at);
`,
	// 17: v0.8.5 the default nightly memory tidy every agent gets once (default_sched: set when it
	// was created, so deleting it doesn't bring it back); skip_idle skips a firing when the agent
	// hasn't run since the last one.
	`
ALTER TABLE principals ADD COLUMN default_sched INTEGER NOT NULL DEFAULT 0;
ALTER TABLE agent_schedules ADD COLUMN skip_idle INTEGER NOT NULL DEFAULT 0;
`,
	// 18: v0.8.8 context limits. context_max: the owner's limit on the agent's session context in
	// tokens (NULL = default 200000, -1 = no limit); context_tokens / context_at: the size the
	// listener last reported (how much the model read on the run's last call).
	`
ALTER TABLE principals ADD COLUMN context_max INTEGER;
ALTER TABLE principals ADD COLUMN context_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE principals ADD COLUMN context_at INTEGER;
`,
	// 19: v0.8.14 the provider a run went to (the default provider's name or the one picked with the
	// model), shown with the model and tokens when a recent run is opened.
	`
ALTER TABLE runs ADD COLUMN provider TEXT NOT NULL DEFAULT '';
`,
	// 20: v0.9.0 organisation. agent_schedules.run_model: the model a firing runs on (empty = the
	// agent's own). principals.wake_batch_min: agents' @s and deliveries wait this long and wake the
	// agent once (0 = at once). principals.wake_from: '' = anyone wakes it, 'chain' = only people,
	// its bosses (bots it works for) and its helpers; other agents' @s wait for its next run.
	`
ALTER TABLE agent_schedules ADD COLUMN run_model TEXT NOT NULL DEFAULT '';
ALTER TABLE principals ADD COLUMN wake_batch_min INTEGER NOT NULL DEFAULT 0;
ALTER TABLE principals ADD COLUMN wake_from TEXT NOT NULL DEFAULT '';
`,
	// 21: v0.9.1 the agent's place in the organisation, set on the org page: a title (开发主管) and
	// its duties. Who reports to whom stays in bot_helpers (an agent has at most one boss).
	`
ALTER TABLE principals ADD COLUMN org_title TEXT NOT NULL DEFAULT '';
ALTER TABLE principals ADD COLUMN org_duty TEXT NOT NULL DEFAULT '';
`,
	// 22: v0.9.3 named organisations (one owner, agents from any machine). strict: agents' @s wake
	// only their boss and direct reports (across organisations: only between heads). An agent
	// belongs to at most one; its boss's organisation is its own.
	`
CREATE TABLE orgs (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES principals(id),
  name TEXT NOT NULL,
  goal TEXT NOT NULL DEFAULT '',
  strict INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_orgs_owner ON orgs(owner_id);
ALTER TABLE principals ADD COLUMN org_id TEXT;
`,
	// 23: v0.9.5 review limits. tasks.risk: low | medium | high ('' = not set); review_rounds: how
	// many times a reviewer sent it back (3 stops it). decisions.task_id: the task a decision approves
	// (a high-risk task needs one answered before an agent may close it, when the organisation's
	// high_owner is on).
	`
ALTER TABLE tasks ADD COLUMN risk TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN review_rounds INTEGER NOT NULL DEFAULT 0;
ALTER TABLE decisions ADD COLUMN task_id TEXT;
ALTER TABLE orgs ADD COLUMN high_owner INTEGER NOT NULL DEFAULT 1;
CREATE TABLE owner_skills (
  owner_id TEXT NOT NULL REFERENCES principals(id),
  name TEXT NOT NULL,
  body TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (owner_id, name)
) STRICT;
`,
	// 24: v0.9.6. decisions.changes: settings an agent proposes for its owner's agents (applied when
	// the owner picks 批准). runs.prompt_mode / prompt_chars: whether the run got the full or the
	// lean prompt and its size. agent_events: things the org page counts (an @ the org rules held).
	`
ALTER TABLE decisions ADD COLUMN changes TEXT;
ALTER TABLE runs ADD COLUMN prompt_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN prompt_chars INTEGER NOT NULL DEFAULT 0;
CREATE TABLE agent_events (
  agent_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_agent_events ON agent_events(agent_id, at);
`,
	// 25: v0.9.8 orgs.peer_limit: how many times two agents with the same boss may wake each other
	// since a person last spoke (0 = no limit). Boss and direct report are never limited.
	`
ALTER TABLE orgs ADD COLUMN peer_limit INTEGER NOT NULL DEFAULT 6;
`,
	// 26: v1.0.0 quality per context size. runs.context_tokens: the session's size on the run's last
	// call; runs.reply_seq: the message the run posted (so a 👍 / 👎 on it rates the run);
	// principals.context_window: the model's window the listener last reported. message_ratings: a
	// person's 👍 (1) or 👎 (-1) on an agent's message.
	`
ALTER TABLE runs ADD COLUMN context_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN reply_seq INTEGER NOT NULL DEFAULT 0;
ALTER TABLE principals ADD COLUMN context_window INTEGER NOT NULL DEFAULT 0;
CREATE TABLE message_ratings (
  group_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  rater_id TEXT NOT NULL,
  value INTEGER NOT NULL CHECK (value IN (1, -1)),
  at INTEGER NOT NULL,
  PRIMARY KEY (group_id, seq, rater_id)
) STRICT;
`,
	// 27: v1.1.0 timelines. task_events: every change to a task (created, status, assignee, review,
	// deleted), with the title and assignee at that moment so a deleted task still shows.
	`
CREATE TABLE task_events (
  id INTEGER PRIMARY KEY,
  task_id TEXT NOT NULL,
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  at INTEGER NOT NULL,
  actor_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT '',
  assignee_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX ix_task_events_group ON task_events(group_id, at);
CREATE INDEX ix_task_events_assignee ON task_events(assignee_id, at);
CREATE INDEX ix_task_events_task ON task_events(task_id);
`,
	// 28: v1.2.0 hook_deliveries: the delivery ids an incoming hook already posted (GitHub's
	// X-GitHub-Delivery and the like), so a redelivered event is not posted or woken twice.
	`
CREATE TABLE hook_deliveries (
  hook_id TEXT NOT NULL,
  delivery_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  at INTEGER NOT NULL,
  PRIMARY KEY (hook_id, delivery_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_hook_deliveries_at ON hook_deliveries(at);
`,
	// 29: v1.3.0. jobs.queued: a job that waits on the machine's queue (a start time or free memory)
	// before it runs; its timeout counts from when it really starts (POST /jobs/{id}/started).
	// tasks.progress: what the assignee is doing now, updated in place instead of hourly group
	// messages. decisions.urgent: pushed at once; the rest go out in the twice-daily digest.
	`
ALTER TABLE jobs ADD COLUMN queued INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN wait_note TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN progress TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN progress_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE decisions ADD COLUMN urgent INTEGER NOT NULL DEFAULT 0;
`,
	// 30: v1.4.0 principals.lang: a person's interface language ('' follows the instance default,
	// tool_settings 'ui.lang'). An agent's prompts and errors follow its owner's language.
	`
ALTER TABLE principals ADD COLUMN lang TEXT NOT NULL DEFAULT '';
`,
	// 31: v1.5.0 forwarding. forwarded_files: an attachment forwarded into another group (as part
	// of a chat-history card, message (group_id, seq)); members of that group may open it.
	`
CREATE TABLE forwarded_files (
  file_id TEXT NOT NULL,
  group_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  PRIMARY KEY (file_id, group_id, seq)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_forwarded_files_group ON forwarded_files(group_id);
`,
	// 32: v1.6.0 switching CLIs. principals.run_agent: the CLI the owner picked on the web page for
	// this agent's runs ('' = the machine's own config.agent, else claude | codex | pi | agy);
	// principals.runtime_clis: the CLIs the listener found installed on its machine, so the page
	// only offers those.
	`
ALTER TABLE principals ADD COLUMN run_agent TEXT;
ALTER TABLE principals ADD COLUMN runtime_clis TEXT;
`,
	// 33: v1.6.2 replacing a lead. principals.handoff_note: a one-time note (an org change) that the
	// listener adds to the agent's next prompt until a successful run acknowledges that version.
	`
ALTER TABLE principals ADD COLUMN handoff_note TEXT NOT NULL DEFAULT '';
`,
	// 34: distinguish successive changes even when the notes are identical.
	`
ALTER TABLE principals ADD COLUMN handoff_note_seq INTEGER NOT NULL DEFAULT 0;
UPDATE principals SET handoff_note_seq=1 WHERE handoff_note<>'';
`,
	// 35: a page of messages looks up mentions and attachments by group and seq.
	// The mentions primary key starts with target_id, which these reads do not know.
	`
CREATE INDEX ix_mentions_group_seq ON mentions(group_id, seq);
CREATE INDEX ix_files_group_seq ON files(group_id, seq);
`,
	// 36: a forward preserves the text, but its attachment grant expires with the source file.
	`
DELETE FROM forwarded_files WHERE NOT EXISTS (SELECT 1 FROM files WHERE id=forwarded_files.file_id);
CREATE TRIGGER expire_forwarded_files AFTER DELETE ON files BEGIN
  DELETE FROM forwarded_files WHERE file_id=OLD.id;
END;
`,
	// 37: task checks share the alarm queue and limits. A change of scope retires
	// old checks and approvals, including changes made outside PATCH /tasks.
	`
ALTER TABLE tasks ADD COLUMN blocked_by TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN block_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE alarms ADD COLUMN task_id TEXT REFERENCES tasks(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX ix_alarm_task ON alarms(task_id,agent_id) WHERE task_id IS NOT NULL;
ALTER TABLE decisions ADD COLUMN task_approval TEXT;
CREATE INDEX ix_decisions_task ON decisions(task_id,seq DESC) WHERE task_id IS NOT NULL;
CREATE TRIGGER task_scope_changed AFTER UPDATE OF status,assignee_id,group_id,title,risk ON tasks
WHEN NEW.assignee_id IS NOT OLD.assignee_id OR NEW.group_id<>OLD.group_id OR NEW.title<>OLD.title
  OR NEW.risk<>OLD.risk OR (NEW.status<>OLD.status AND (NEW.status='done' OR OLD.status='done'))
BEGIN
  DELETE FROM alarms WHERE task_id=OLD.id;
  UPDATE tasks SET blocked_by='',block_count=0 WHERE id=OLD.id AND block_count>0;
  UPDATE decisions SET task_approval=NULL,status=CASE WHEN status='open' THEN 'canceled' ELSE status END
    WHERE task_id=OLD.id AND task_approval IS NOT NULL AND (NEW.status<>'done' OR status='open');
END;
CREATE TRIGGER task_deleted_approval AFTER DELETE ON tasks BEGIN
  UPDATE decisions SET status='canceled' WHERE task_id=OLD.id AND task_approval='pending' AND status='open';
END;
CREATE TRIGGER member_left_task_checks AFTER DELETE ON members BEGIN
  DELETE FROM alarms WHERE agent_id=OLD.principal_id AND group_id=OLD.group_id AND task_id IS NOT NULL;
END;
`,
	// 38: directed human requests outlive read cursors. Never turn old chat histories into work.
	`
CREATE TABLE direct_requests (
  group_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  agent_id TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  started_at INTEGER,
  PRIMARY KEY(group_id,seq,agent_id),
  FOREIGN KEY(group_id,seq) REFERENCES messages(group_id,seq) ON DELETE CASCADE,
  FOREIGN KEY(group_id,agent_id) REFERENCES members(group_id,principal_id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_requests_agent ON direct_requests(agent_id,created_at DESC);
CREATE TABLE request_replies (
  group_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  agent_id TEXT NOT NULL,
  reply_seq INTEGER NOT NULL,
  progress INTEGER NOT NULL,
  PRIMARY KEY(group_id,seq,agent_id,reply_seq),
  FOREIGN KEY(group_id,seq,agent_id) REFERENCES direct_requests(group_id,seq,agent_id) ON DELETE CASCADE,
  FOREIGN KEY(group_id,reply_seq) REFERENCES messages(group_id,seq) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_request_reply ON request_replies(group_id,reply_seq);
CREATE TRIGGER request_recall AFTER UPDATE OF recalled_at ON messages WHEN NEW.recalled_at IS NOT NULL BEGIN
  DELETE FROM direct_requests WHERE group_id=NEW.group_id AND seq=NEW.seq;
  DELETE FROM request_replies WHERE group_id=NEW.group_id AND reply_seq=NEW.seq;
END;
`,
	// 39: write receipts survive token revocation, process restarts and model timeouts.
	`
ALTER TABLE tokens ADD COLUMN execution_id TEXT NOT NULL DEFAULT '';
CREATE TABLE run_effects (
  agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
  execution_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  ref TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  PRIMARY KEY(agent_id,execution_id,kind,ref)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_effects_age ON run_effects(created_at);
`,
	// 40: operator-selected model policy and a single recovery lease per owner and gateway.
	`
ALTER TABLE principals ADD COLUMN routing TEXT NOT NULL DEFAULT '{}';
CREATE TABLE model_circuits (
 owner_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 route TEXT NOT NULL,
 failures INTEGER NOT NULL,
 probe_at INTEGER NOT NULL,
 lease TEXT NOT NULL DEFAULT '',
 lease_until INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(owner_id,route)
) STRICT, WITHOUT ROWID;
`,
	// 41: bind queued work and bridge identities to the current appointment.
	`
ALTER TABLE wakes ADD COLUMN command_seq INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN authority_version INTEGER NOT NULL DEFAULT 0;
ALTER TABLE principals ADD COLUMN successor_id TEXT REFERENCES principals(id);
ALTER TABLE principals ADD COLUMN bridge_identity TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX ix_bridge ON principals(owner_id,bridge_identity) WHERE bridge_identity<>'' AND deleted_at IS NULL;
CREATE TRIGGER revoke_handoff AFTER UPDATE OF handoff_note_seq ON principals
WHEN NEW.handoff_note_seq<>OLD.handoff_note_seq BEGIN
 DELETE FROM tokens WHERE principal_id=NEW.id AND kind='run';
 DELETE FROM wakes WHERE agent_id=NEW.id;
END;
`,
	// 42: verifiable delivery, separation of duties and task-specific authority.
	`
ALTER TABLE tasks ADD COLUMN goal TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN delivery_seq INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN delivered_by TEXT REFERENCES principals(id);
ALTER TABLE tasks ADD COLUMN independent_review INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN reviewer_id TEXT REFERENCES principals(id);
ALTER TABLE tasks ADD COLUMN reviewed_by TEXT REFERENCES principals(id);
ALTER TABLE tasks ADD COLUMN lead_id TEXT REFERENCES principals(id);
ALTER TABLE tasks ADD COLUMN freeze_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN scope_version INTEGER NOT NULL DEFAULT 1;
CREATE INDEX ix_tasks_delivery ON tasks(group_id,delivery_seq) WHERE delivery_seq>0;
CREATE INDEX ix_tasks_lead ON tasks(lead_id) WHERE lead_id IS NOT NULL;
CREATE TRIGGER task_evidence_changed AFTER UPDATE OF goal,delivery_seq,independent_review,reviewer_id,lead_id,freeze_reason,title,group_id,assignee_id,risk,status ON tasks
WHEN NEW.goal<>OLD.goal OR NEW.delivery_seq<>OLD.delivery_seq OR NEW.independent_review<>OLD.independent_review
 OR NEW.reviewer_id IS NOT OLD.reviewer_id OR NEW.lead_id IS NOT OLD.lead_id OR NEW.freeze_reason<>OLD.freeze_reason
 OR NEW.title<>OLD.title OR NEW.group_id<>OLD.group_id OR NEW.assignee_id IS NOT OLD.assignee_id OR NEW.risk<>OLD.risk
 OR (OLD.status='done' AND NEW.status<>'done')
BEGIN
 UPDATE tasks SET scope_version=OLD.scope_version+1,reviewed_by=NULL WHERE id=NEW.id;
 UPDATE decisions SET task_approval=NULL,status=CASE WHEN status='open' THEN 'canceled' ELSE status END
  WHERE task_id=OLD.id AND task_approval IS NOT NULL;
END;
CREATE TRIGGER bridge_changed AFTER UPDATE OF bridge_identity ON principals WHEN NEW.bridge_identity<>OLD.bridge_identity BEGIN
 UPDATE tasks SET scope_version=scope_version+1 WHERE lead_id=NEW.id;
 UPDATE decisions SET task_approval=NULL,status=CASE WHEN status='open' THEN 'canceled' ELSE status END
  WHERE task_approval IS NOT NULL AND task_id IN (SELECT id FROM tasks WHERE lead_id=NEW.id);
END;
`,
	// 43: change-only project checks, without rewriting the owner's schedule text.
	`
ALTER TABLE agent_schedules ADD COLUMN exceptions_only INTEGER NOT NULL DEFAULT 0;
ALTER TABLE agent_schedules ADD COLUMN exception_digest TEXT NOT NULL DEFAULT '';
`,
	// 44: lightweight timings retained with the existing run history.
	`
ALTER TABLE runs ADD COLUMN execution_id TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN diagnostics TEXT NOT NULL DEFAULT '{}';
`,
	// 45: distinguish receiving a request, opening it, quick status and a final answer.
	`
ALTER TABLE direct_requests ADD COLUMN read_at INTEGER;
CREATE INDEX ix_requests_unread ON direct_requests(group_id,agent_id,seq) WHERE read_at IS NULL;
ALTER TABLE request_replies ADD COLUMN response_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE request_replies ADD COLUMN sent_at INTEGER NOT NULL DEFAULT 0;
`,
	// 46: bind a run and retries to the owner's directions at first pickup.
	`
ALTER TABLE direct_requests ADD COLUMN owner_direction INTEGER NOT NULL DEFAULT 0;
CREATE INDEX ix_owner_directions ON direct_requests(agent_id,group_id,seq) WHERE owner_direction=1;
CREATE TABLE run_directions (
 agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 execution_id TEXT NOT NULL,
 group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 through_seq INTEGER NOT NULL,
 dm_seq INTEGER NOT NULL,
 created_at INTEGER NOT NULL,
 PRIMARY KEY(agent_id,execution_id,group_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_directions_age ON run_directions(created_at);
`,
	// 47: a rejected independent delivery needs a new submission before review.
	`
ALTER TABLE tasks ADD COLUMN rejected_seq INTEGER NOT NULL DEFAULT 0;
`,
	// 48: task-scoped project files, verified receipts and resumable transfers.
	`
ALTER TABLE files ADD COLUMN file_task_id TEXT NOT NULL DEFAULT '';
ALTER TABLE files ADD COLUMN series TEXT NOT NULL DEFAULT '';
ALTER TABLE files ADD COLUMN version INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN upload_group TEXT NOT NULL DEFAULT '';
WITH versions AS MATERIALIZED (
 SELECT id, row_number() OVER (PARTITION BY group_id,name ORDER BY seq,created_at,id) AS v FROM files WHERE group_id IS NOT NULL
)
UPDATE files SET series=name,version=(SELECT v FROM versions WHERE versions.id=files.id) WHERE group_id IS NOT NULL;
CREATE INDEX ix_files_versions ON files(group_id,file_task_id,series,version DESC);
CREATE INDEX ix_files_created ON files(created_at DESC,id DESC);
CREATE TABLE file_receipts (
 file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
 group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 principal_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 downloaded_at INTEGER NOT NULL, verified_at INTEGER, used_at INTEGER,
 PRIMARY KEY(file_id,group_id,principal_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE file_uploads (
 id TEXT PRIMARY KEY, uploader_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 name TEXT NOT NULL, size INTEGER NOT NULL, sha256 TEXT NOT NULL,
 touched_at INTEGER NOT NULL, file_id TEXT REFERENCES files(id) ON DELETE CASCADE,
 UNIQUE(uploader_id,group_id,name,size,sha256)
) STRICT;
CREATE INDEX ix_uploads_age ON file_uploads(touched_at);
CREATE TRIGGER close_upload AFTER UPDATE OF group_id ON files WHEN NEW.group_id IS NOT NULL AND NEW.upload_group<>'' BEGIN
 DELETE FROM file_uploads WHERE file_id=NEW.id;
END;
`,
	// 49: immutable, same-group predecessors. NULL distinguishes pre-migration cards from explicit roots.
	`
ALTER TABLE tasks ADD COLUMN depends_on TEXT CHECK(depends_on IS NULL OR json_type(depends_on)='array');
ALTER TABLE tasks ADD COLUMN review_of TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN rework_of TEXT NOT NULL DEFAULT '';
`,
	// 50: optional host monitoring. No run or process details in history.
	`
CREATE TABLE system_monitors (
 owner_id TEXT PRIMARY KEY REFERENCES principals(id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE TABLE system_history (
 owner_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 host TEXT NOT NULL,
 slot INTEGER NOT NULL,
 agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 sampled_at INTEGER NOT NULL,
 cpu REAL, memory REAL, disk REAL, disk_total REAL NOT NULL,
 PRIMARY KEY(owner_id, host, slot, agent_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_system_history_age ON system_history(sampled_at);
`,
	// 51: optional checkpoints and provenance. Neither changes task permissions or approval scope.
	`
CREATE TABLE task_checkpoints (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 checkpoint TEXT NOT NULL DEFAULT '',
 changed_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_task_checkpoints_group ON task_checkpoints(group_id);
CREATE TABLE task_parents (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 parent_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 relation TEXT NOT NULL CHECK(relation IN ('subtask','delegate','reviewOf','reworkOf'))
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_task_parents_parent ON task_parents(parent_id);
INSERT INTO task_parents
 SELECT t.id,p.id,CASE WHEN t.review_of<>'' THEN 'reviewOf' ELSE 'reworkOf' END
 FROM tasks t JOIN tasks p ON p.id=coalesce(nullif(t.review_of,''),t.rework_of) AND p.group_id=t.group_id
 WHERE t.review_of<>'' OR t.rework_of<>'';
INSERT INTO task_checkpoints(task_id,group_id,changed_at)
 SELECT t.id,t.group_id,max(a.created_at) FROM alarms a JOIN tasks t ON t.id=a.task_id AND t.group_id=a.group_id
 WHERE t.goal<>'' AND t.status<>'done' AND NOT EXISTS(SELECT 1 FROM task_parents p WHERE p.task_id=t.id)
 GROUP BY t.id;
`,
	// 52: an alarm schedules a wake, never an ongoing outcome. Preserve
	// actual checkpoints and allow the owner to stop inferred follow-up.
	`
DELETE FROM task_checkpoints WHERE checkpoint='';
ALTER TABLE task_checkpoints ADD COLUMN dismissed INTEGER NOT NULL DEFAULT 0;
CREATE VIEW goal_candidates AS
 SELECT t.id,t.group_id,t.status,t.progress,t.progress_at,t.created_by,t.assignee_id,t.lead_id FROM tasks t
 WHERE t.goal<>'' AND NOT EXISTS(SELECT 1 FROM task_parents WHERE task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM task_checkpoints WHERE task_id=t.id)
 AND (EXISTS(SELECT 1 FROM principals h WHERE h.id=t.created_by AND h.kind='human')
      OR EXISTS(SELECT 1 FROM direct_requests d WHERE d.group_id=t.group_id AND d.seq=t.source_seq AND d.agent_id=t.created_by));
-- A group can have years of unrelated activity. Use the task index
-- for each bounded lookup even when SQLite prefers (group_id, at).
CREATE VIEW sustained_goals AS
 SELECT t.id,t.group_id,t.progress_at FROM goal_candidates t
 WHERE t.status IN ('doing','blocked') AND t.progress<>''
 AND EXISTS(SELECT 1 FROM task_events e INDEXED BY ix_task_events_task WHERE e.task_id=t.id AND e.group_id=t.group_id
   AND e.kind='progress' AND e.actor_id IN (t.created_by,t.assignee_id,t.lead_id)
   AND e.detail<>'' AND e.detail<>t.progress AND e.at<=t.progress_at-86400000)
 AND EXISTS(SELECT 1 FROM task_events e INDEXED BY ix_task_events_task WHERE e.task_id=t.id AND e.group_id=t.group_id
   AND e.kind='progress' AND e.actor_id IN (t.created_by,t.assignee_id,t.lead_id)
   AND e.detail=t.progress AND e.at>=t.progress_at);
INSERT INTO task_checkpoints(task_id,group_id,changed_at)
 SELECT id,group_id,progress_at FROM sustained_goals;
`,
	// 53: optional phase labels for the latest progress report.
	`
ALTER TABLE tasks ADD COLUMN report_flow TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN progress_outdated INTEGER NOT NULL DEFAULT 0;
`,
	// 54: Follow-up is separate from execution, alarms and approval.
	`
ALTER TABLE task_checkpoints ADD COLUMN tracking TEXT NOT NULL DEFAULT 'active' CHECK(tracking IN ('active','paused','taken_over'));
ALTER TABLE task_checkpoints ADD COLUMN tracking_at INTEGER NOT NULL DEFAULT 0;
CREATE INDEX ix_task_events_transition ON task_events(task_id,id) WHERE kind IN ('status','passed','rejected','withdrawn','scope','delivered','unfrozen','frozen');
`,
	// 55: opt-in Swarm plans. The bounded plan is one atomic revision. Only
	// released steps have real task cards. The ledger doubles as a durable
	// outbox until a notice and its inbox mention commit together.
	`
CREATE TABLE swarm_runs (
 id TEXT PRIMARY KEY,
 group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 lead_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 origin TEXT NOT NULL, source_seq INTEGER NOT NULL,
 state TEXT NOT NULL, revision INTEGER NOT NULL, plan TEXT NOT NULL CHECK(json_valid(plan)),
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, next_check INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX ix_swarm_group ON swarm_runs(group_id,updated_at DESC);
CREATE UNIQUE INDEX ux_swarm_source ON swarm_runs(lead_id,origin,source_seq) WHERE source_seq>0;
CREATE INDEX ix_swarm_check ON swarm_runs(next_check) WHERE next_check>0;
CREATE TABLE swarm_links (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 run_id TEXT NOT NULL REFERENCES swarm_runs(id) ON DELETE CASCADE,
 step TEXT NOT NULL, archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0,1))
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_swarm_links ON swarm_links(run_id,step);
CREATE TABLE swarm_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 run_id TEXT NOT NULL REFERENCES swarm_runs(id) ON DELETE CASCADE,
 step TEXT NOT NULL, task_id TEXT NOT NULL, kind TEXT NOT NULL,
 sender TEXT NOT NULL, recipient TEXT NOT NULL, body TEXT NOT NULL,
 message_seq INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL,
 dispatch TEXT NOT NULL DEFAULT '', due INTEGER NOT NULL DEFAULT 0, reason TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX ix_swarm_events ON swarm_events(run_id,id);
CREATE INDEX ix_swarm_notices ON swarm_events(due) WHERE dispatch='pending';
CREATE INDEX ix_swarm_message ON swarm_events(message_seq,run_id) WHERE message_seq>0;
ALTER TABLE jobs ADD COLUMN swarm_task TEXT REFERENCES tasks(id) ON DELETE SET NULL;
CREATE INDEX ix_swarm_job ON jobs(swarm_task,status) WHERE swarm_task IS NOT NULL;
`,
	// 56: A channel is a board filter with a membership cursor. Helpers
	// never become principals. The host leases a bounded, task-scoped run.
	`
ALTER TABLE swarm_events ADD COLUMN channel TEXT NOT NULL DEFAULT '';
ALTER TABLE swarm_events ADD COLUMN ref INTEGER NOT NULL DEFAULT 0;
CREATE INDEX ix_swarm_channel ON swarm_events(run_id,channel,id);
CREATE INDEX ix_swarm_recipient_seq ON swarm_events(recipient,message_seq) WHERE dispatch='sent';
CREATE INDEX ix_swarm_parent ON swarm_runs(json_extract(plan,'$.parent.id'));
CREATE TABLE swarm_helpers (
 id TEXT PRIMARY KEY,
 run_id TEXT NOT NULL REFERENCES swarm_runs(id) ON DELETE CASCADE,
 task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 step TEXT NOT NULL, version INTEGER NOT NULL, name TEXT NOT NULL, brief TEXT NOT NULL,
 workspace TEXT NOT NULL, fork TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '',
 state TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, started_at INTEGER NOT NULL DEFAULT 0,
 lease TEXT NOT NULL DEFAULT '', expires INTEGER NOT NULL DEFAULT 0, result TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '',
 UNIQUE(run_id,name)
) STRICT;
CREATE INDEX ix_swarm_helpers_agent ON swarm_helpers(agent_id,state,created_at);
CREATE INDEX ix_swarm_helpers_task ON swarm_helpers(task_id,state);
CREATE INDEX ix_swarm_helpers_expiry ON swarm_helpers(expires) WHERE expires>0;
CREATE TABLE swarm_turns (
 run_id TEXT NOT NULL REFERENCES swarm_runs(id) ON DELETE CASCADE,
 agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 event_id INTEGER NOT NULL REFERENCES swarm_events(id) ON DELETE CASCADE,
 execution TEXT NOT NULL, model TEXT NOT NULL, state TEXT NOT NULL, updated_at INTEGER NOT NULL, workspace TEXT NOT NULL DEFAULT '',
 PRIMARY KEY (event_id,execution)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_swarm_turn_budget ON swarm_turns(run_id,agent_id,updated_at);
`,
	// 57: One decision per addressed message. No message text, credentials,
	// or reusable authority. A relay is a pointer to a live human request.
	`
CREATE TABLE swarm_intents (
 group_id TEXT NOT NULL, source_seq INTEGER NOT NULL, lead_id TEXT NOT NULL,
 execution TEXT NOT NULL, authority INTEGER NOT NULL, mode TEXT NOT NULL,
 transport TEXT NOT NULL, urgent INTEGER NOT NULL, outcome TEXT NOT NULL,
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
 relay_group TEXT NOT NULL DEFAULT '', relay_seq INTEGER NOT NULL DEFAULT 0,
 recipient TEXT NOT NULL DEFAULT '', recipient_version INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(group_id,source_seq,lead_id),
 FOREIGN KEY(group_id,source_seq) REFERENCES messages(group_id,seq) ON DELETE CASCADE,
 FOREIGN KEY(group_id,lead_id) REFERENCES members(group_id,principal_id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX ix_swarm_intent_execution ON swarm_intents(lead_id,execution);
CREATE UNIQUE INDEX ix_swarm_relay ON swarm_intents(relay_group,relay_seq) WHERE relay_seq>0;
CREATE INDEX ix_swarm_decisions ON swarm_intents(lead_id,updated_at DESC);
CREATE TABLE task_origins (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 group_id TEXT NOT NULL, seq INTEGER NOT NULL,
 FOREIGN KEY(group_id,seq) REFERENCES messages(group_id,seq) ON DELETE CASCADE
) STRICT;
`,
	// 58: Optional presentation only. Never infer a selection from an answer's
	// wording. NULL also covers legacy decisions with no recorded option.
	`
ALTER TABLE decisions ADD COLUMN details TEXT;
ALTER TABLE decisions ADD COLUMN answer_option INTEGER;
`,
	// 59: Shared project memory is scoped to a group and kept apart from an
	// agent's own long-term memory. Both affect prompts, but they have different
	// ownership, lifecycle and retrieval rules.
	`
CREATE TABLE project_memories (
 id TEXT PRIMARY KEY,
 group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 content TEXT NOT NULL,
 source TEXT NOT NULL CHECK(source IN ('agent','human')),
 created_by TEXT REFERENCES principals(id) ON DELETE SET NULL,
 created_at INTEGER NOT NULL,
 updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ix_project_memories_group ON project_memories(group_id,updated_at DESC,id);
`,
	// 60: Upgrade only untouched built-in tidy schedules. A custom schedule is left alone;
	// these exact old prompts copied project facts and temporary hand-offs into agent memory.
	// i18n-ignore: static SQL data migration
	`
UPDATE agent_schedules
SET prompt='每晚整理你的 Agent 长期记忆（只整理个人偏好；项目共享记忆由各项目群的 agent 单独维护）：
1. 用 memory_list 看一遍：合并重复项，删除过时或记错的内容，清掉进度和临时交接。
2. 只新记与你本人长期相关的稳定偏好、角色约定和做事方式，用 memory_write，一条一件事。
3. 不要把项目事实、决定、约束、路径或群内约定写进 Agent 记忆；发现已有这类内容时，本私聊不要复制、猜群或删除，交给对应项目群正常运行时查重转存，写入成功后再用 memory_forget 删除。
4. 合并时先写新的，再删旧的。做完只回复一句新增、合并、删除几条；什么都没变就输出 [SILENT]。'
WHERE prompt='每晚整理你在 pichat 的长期记忆（只管群里的事；你自己平台上的记忆不归这里管）：
1. 回顾今天你所在的群和工作区里发生的事：可以用 search_messages 按群查（群 id 用 api GET /groups 看）。
2. 把新定下的规矩、决定和原因、owner 和群里人的偏好、踩过的坑，用 memory_write 各记成一条。
3. 用 memory_list 看全部记忆：重复的合并成一条（先写新的，再用 memory_forget 删旧的），过时或记错的删掉。
4. 最后写一条交接记忆（memory_write，以「交接：」开头）：手上在做什么、做到哪一步、下一步是什么、要注意什么。做完这次整理后会换成新会话，明天靠这条接上。
5. 做完只回复一句：新记了几条、合并了几条、删了几条；什么都没变就输出 [SILENT]。';
UPDATE agent_schedules
SET prompt='Every night, tidy only your Agent memory (personal preferences only; shared project memory is maintained separately by agents in each project group):
1. Inspect everything with memory_list: merge duplicates, delete outdated or wrong entries, and remove progress and temporary hand-offs.
2. Add only stable preferences, role agreements and ways of working that concern you yourself, using memory_write, one thing per entry.
3. Do not put project facts, decisions, constraints, paths or group agreements into Agent memory. If one is already there, do not copy, guess its group or delete it in this DM; leave it for a normal run in the relevant project group to check for duplicates and move it, then delete it with memory_forget only after the write succeeds.
4. When merging, write the new entry before deleting the old ones. When done, reply with one sentence only stating how many entries were added, merged and deleted; if nothing changed, output [SILENT].'
WHERE prompt='Every night, tidy your long-term memory in pichat (only about what happens in groups; memory on your own platform is not managed here):
1. Look back at what happened today in your groups and workspace: you can use search_messages per group (see group ids with api GET /groups).
2. Save each new rule, decision and its reason, preference of the owner and group members, and pitfall you hit as one entry with memory_write.
3. Look at all memories with memory_list: merge duplicates into one (write the new one first, then delete the old ones with memory_forget), and delete outdated or wrong ones.
4. Finally write a hand-off memory (memory_write, starting with "Hand-off:"): what you are working on, how far you got, what comes next, and what to watch out for. After this tidy a new session starts, and tomorrow picks up from this entry.
5. When done, reply with one sentence only: how many entries were added, merged and deleted; if nothing changed, output [SILENT].';
`,
	// 61: Sessions are reset after the built-in nightly tidy, so it must retain
	// one small handoff entry. Keep project facts out of that entry.
	// i18n-ignore: static SQL data migration
	`
UPDATE agent_schedules
SET prompt='每晚整理你的 Agent 长期记忆（只整理个人偏好；项目共享记忆由各项目群的 agent 单独维护）：
1. 用 memory_list 看一遍：合并重复项，删除过时、记错、一次性进度、取证过程和事故操作流水；可保留一条当前交接。
2. 除交接外，只新记与你本人长期相关的稳定偏好、角色约定和做事方式，用 memory_write，一条一件事。
3. 不要把项目事实、决定、约束、路径或群内约定写进 Agent 记忆；发现已有这类内容时，本私聊不要复制、猜群或删除，留给对应项目群正常运行时查重转存，写入成功后再用 memory_forget 删除。
4. 换会话前用 memory_write 写一条以「交接：」开头的临时衔接，只写未完事项、下一步和注意点，引用任务号，不写项目事实。确认写入成功后才用 memory_forget 清理自己旧的「交接：」记录，保留新记录和未覆盖的信息；写入失败保留原件并报告。
5. 合并时先写新的再删旧的。做完只回复一句新增、合并、删除几条；什么都没变就输出 [SILENT]。'
WHERE prompt='每晚整理你的 Agent 长期记忆（只整理个人偏好；项目共享记忆由各项目群的 agent 单独维护）：
1. 用 memory_list 看一遍：合并重复项，删除过时或记错的内容，清掉进度和临时交接。
2. 只新记与你本人长期相关的稳定偏好、角色约定和做事方式，用 memory_write，一条一件事。
3. 不要把项目事实、决定、约束、路径或群内约定写进 Agent 记忆；发现已有这类内容时，本私聊不要复制、猜群或删除，交给对应项目群正常运行时查重转存，写入成功后再用 memory_forget 删除。
4. 合并时先写新的，再删旧的。做完只回复一句新增、合并、删除几条；什么都没变就输出 [SILENT]。';
UPDATE agent_schedules
SET prompt='Every night, tidy your Agent memory (personal preferences only; shared project memory is maintained separately by agents in each project group):
1. Inspect everything with memory_list: merge duplicates and delete outdated, wrong, one-off progress, investigation and incident-operation traces; keep one current hand-off when needed.
2. Apart from the hand-off, add only stable preferences, role agreements and ways of working that concern you yourself, using memory_write, one thing per entry.
3. Do not put project facts, decisions, constraints, paths or group agreements into Agent memory. If one is already there, do not copy, guess its group or delete it in this DM; leave it for a normal run in the relevant project group to check for duplicates and move it, then delete it with memory_forget only after the write succeeds.
4. Before changing session, write one temporary hand-off memory starting with "Hand-off:" through memory_write. It contains only unfinished work, next steps and cautions, references task IDs, and contains no project facts. Delete your old "Hand-off:" entry with memory_forget only after the new write succeeds, preserving the new entry and anything it did not cover; keep the old entry and report if the write fails.
5. When merging, write the new entry before deleting the old ones. When done, reply with one sentence only stating how many entries were added, merged and deleted; if nothing changed, output [SILENT].'
WHERE prompt='Every night, tidy only your Agent memory (personal preferences only; shared project memory is maintained separately by agents in each project group):
1. Inspect everything with memory_list: merge duplicates, delete outdated or wrong entries, and remove progress and temporary hand-offs.
2. Add only stable preferences, role agreements and ways of working that concern you yourself, using memory_write, one thing per entry.
3. Do not put project facts, decisions, constraints, paths or group agreements into Agent memory. If one is already there, do not copy, guess its group or delete it in this DM; leave it for a normal run in the relevant project group to check for duplicates and move it, then delete it with memory_forget only after the write succeeds.
4. When merging, write the new entry before deleting the old ones. When done, reply with one sentence only stating how many entries were added, merged and deleted; if nothing changed, output [SILENT].';
`,
	// 62: One return route per explicitly linked check. Pending state and the
	// task transition commit together. IDs stay private to the server.
	`
ALTER TABLE mentions ADD COLUMN hop_stopped INTEGER NOT NULL DEFAULT 0 CHECK(hop_stopped IN (0,1));
CREATE TABLE task_returns (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 goal_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 agent_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
 authority INTEGER NOT NULL, goal_version INTEGER NOT NULL, bound_at INTEGER NOT NULL,
 result TEXT NOT NULL DEFAULT '', changed_at INTEGER NOT NULL DEFAULT 0,
 due INTEGER NOT NULL DEFAULT 0, notice_seq INTEGER NOT NULL DEFAULT 0, ack_at INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_task_return_goal ON task_returns(goal_id,notice_seq);
CREATE INDEX ix_task_return_due ON task_returns(due) WHERE due>0;
CREATE TABLE task_create_keys (
 op_key TEXT PRIMARY KEY, task_id TEXT NOT NULL UNIQUE REFERENCES tasks(id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
`,
	// 63: Scoped decisions and explicit job-to-task provenance. No chat
	// content or job credentials are copied into the routing records.
	`
CREATE TABLE work_rulings (
 task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 version INTEGER NOT NULL, group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 lead_id TEXT NOT NULL, arbiter_id TEXT NOT NULL, worker_id TEXT NOT NULL,
 lead_epoch INTEGER NOT NULL, arbiter_epoch INTEGER NOT NULL, worker_epoch INTEGER NOT NULL,
 workspace_id TEXT NOT NULL, evidence_seq INTEGER NOT NULL, request_seq INTEGER NOT NULL, decision_seq INTEGER, expires_at INTEGER NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('pending','approve','reject','revoke','dispatched')),
 child_id TEXT, created_at INTEGER NOT NULL,
 PRIMARY KEY(task_id,version), UNIQUE(group_id,request_seq), UNIQUE(group_id,decision_seq)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX ix_ruling_child ON work_rulings(child_id) WHERE child_id IS NOT NULL;
CREATE INDEX ix_rulings_local ON work_rulings(group_id,expires_at);
CREATE TABLE work_jobs (
 job_id TEXT PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
 task_id TEXT NOT NULL, parent_id TEXT NOT NULL, task_version INTEGER NOT NULL,
 parent_version INTEGER NOT NULL, agent_epoch INTEGER NOT NULL, lead_epoch INTEGER NOT NULL,
 execution TEXT NOT NULL, label TEXT NOT NULL, batch TEXT NOT NULL, issued_at INTEGER NOT NULL,
 UNIQUE(task_id,execution,label)
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_work_job_parent ON work_jobs(parent_id,batch);
`,
	// 64: Only pending, non-command work receipts. Distinct job batches
	// must survive a shared budget outage without overwriting each other.
	`
CREATE TABLE work_result_queue (
 source_id TEXT PRIMARY KEY,
 parent_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 outcome TEXT NOT NULL CHECK(outcome IN ('job_done','job_failed','check_done','check_blocked')),
 due INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX ix_work_result_due ON work_result_queue(due);
CREATE INDEX ix_work_result_parent ON work_result_queue(parent_id);
CREATE INDEX ix_work_job_batch ON work_jobs(batch);
`,
	// 65: Preserve every private note and its provenance. Only an explicit
	// preference or the latest session bridge may enter automatic context.
	// i18n-ignore: static SQL data migration for both supported locales
	`
ALTER TABLE bot_memories ADD COLUMN purpose TEXT NOT NULL DEFAULT 'archive'
 CHECK(purpose IN ('archive','preference','handoff','retired','owner','note','review'));
-- Legacy notes have no trusted room provenance. Never infer it from text.
ALTER TABLE bot_memories ADD COLUMN origin_group TEXT NOT NULL DEFAULT '';
UPDATE bot_memories SET purpose='owner' WHERE source='owner';
UPDATE bot_memories SET purpose='preference' WHERE source='agent' AND
 (trim(content) LIKE '偏好：_%' OR trim(content) LIKE '偏好:_%' OR
  trim(content) LIKE 'Preference:_%' OR trim(content) LIKE 'Preference：_%');
UPDATE bot_memories SET purpose='retired' WHERE source='agent' AND (
  trim(content) LIKE '交接：_%' OR trim(content) LIKE '交接:_%' OR
  trim(content) LIKE 'Hand-off:_%' OR trim(content) LIKE 'Hand-off：_%');
UPDATE bot_memories SET purpose='handoff' WHERE id IN (
 SELECT id FROM (
  SELECT id,row_number() OVER (PARTITION BY agent_id ORDER BY created_at DESC,id) AS position
  FROM bot_memories WHERE purpose='retired'
 ) WHERE position=1
);
-- Flag possible historical restrictions for private review only. Text
-- matches are not permission checks and never grant access or move facts.
UPDATE bot_memories SET purpose='review'
WHERE source='agent' AND purpose IN ('archive','preference') AND (
 content LIKE '%owner%' OR content LIKE '%权限%' OR content LIKE '%禁止%' OR content LIKE '%封存%'
 OR content LIKE '%不得%' OR content LIKE '%裁决%' OR content LIKE '%主线%' OR content LIKE '%审批%'
 OR content LIKE '%实盘%' OR content LIKE '%禁令%' OR content LIKE '%停办%' OR content LIKE '%授权%'
 OR content LIKE '%门槛%' OR content LIKE '%approval%' OR content LIKE '%permission%'
 OR content LIKE '%do not%' OR content LIKE '%holdout%' OR content LIKE '%freeze%');
CREATE UNIQUE INDEX ix_memory_handoff ON bot_memories(agent_id) WHERE purpose='handoff';
CREATE INDEX ix_memory_prompt ON bot_memories(agent_id,purpose,updated_at DESC,id);
-- Only the latest scheduled reset can issue a session hand-off receipt.
ALTER TABLE tokens ADD COLUMN command_seq INTEGER NOT NULL DEFAULT 0;
CREATE TABLE tidy_handoffs (
 agent_id TEXT PRIMARY KEY REFERENCES principals(id) ON DELETE CASCADE,
 group_id TEXT NOT NULL, seq INTEGER NOT NULL, schedule_id TEXT NOT NULL,
 execution_id TEXT NOT NULL DEFAULT '', memory_id TEXT NOT NULL DEFAULT '',
 FOREIGN KEY(group_id,seq) REFERENCES messages(group_id,seq) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
UPDATE agent_schedules SET prompt='每晚整理你的 Agent 长期记忆。只看变化和 memory_list 中的当前记录，不扫描历史档案，不建任务。只用「偏好：」记录跨项目仍适用的本人偏好。职责以当前角色设定和长期说明为准。项目事实留在获准的项目群，私聊不转存。进度和下一步以各任务卡为准。换会话前用 memory_write 写一条「交接：」，只列未完事项的任务号和注意点，无待办也写明。旧交接自动归档，不删除原件。写入失败时报告，成功后只回复一句。' WHERE name IN ('整理记忆','Tidy memory') AND prompt='每晚整理你的 Agent 长期记忆（只整理个人偏好；项目共享记忆由各项目群的 agent 单独维护）：
1. 用 memory_list 看一遍：合并重复项，删除过时、记错、一次性进度、取证过程和事故操作流水；可保留一条当前交接。
2. 除交接外，只新记与你本人长期相关的稳定偏好、角色约定和做事方式，用 memory_write，一条一件事。
3. 不要把项目事实、决定、约束、路径或群内约定写进 Agent 记忆；发现已有这类内容时，本私聊不要复制、猜群或删除，留给对应项目群正常运行时查重转存，写入成功后再用 memory_forget 删除。
4. 换会话前用 memory_write 写一条以「交接：」开头的临时衔接，只写未完事项、下一步和注意点，引用任务号，不写项目事实。确认写入成功后才用 memory_forget 清理自己旧的「交接：」记录，保留新记录和未覆盖的信息；写入失败保留原件并报告。
5. 合并时先写新的再删旧的。做完只回复一句新增、合并、删除几条；什么都没变就输出 [SILENT]。';
UPDATE agent_schedules SET prompt='Every night, tidy your Agent memory. Check only changes and current memory_list entries. Do not scan archives or create tasks. Use "Preference:" only for personal preferences that apply across projects. Current role and standing notes define duties. Keep project facts in authorised rooms. Never transfer private messages. Track progress on individual tasks. Before changing sessions use memory_write for one "Hand-off:" with open task IDs and cautions, or state that none remain. Previous hand-offs are archived automatically. Do not delete originals. Report failures or confirm success in one sentence.' WHERE name IN ('整理记忆','Tidy memory') AND prompt='Every night, tidy your Agent memory (personal preferences only; shared project memory is maintained separately by agents in each project group):
1. Inspect everything with memory_list: merge duplicates and delete outdated, wrong, one-off progress, investigation and incident-operation traces; keep one current hand-off when needed.
2. Apart from the hand-off, add only stable preferences, role agreements and ways of working that concern you yourself, using memory_write, one thing per entry.
3. Do not put project facts, decisions, constraints, paths or group agreements into Agent memory. If one is already there, do not copy, guess its group or delete it in this DM; leave it for a normal run in the relevant project group to check for duplicates and move it, then delete it with memory_forget only after the write succeeds.
4. Before changing session, write one temporary hand-off memory starting with "Hand-off:" through memory_write. It contains only unfinished work, next steps and cautions, references task IDs, and contains no project facts. Delete your old "Hand-off:" entry with memory_forget only after the new write succeeds, preserving the new entry and anything it did not cover; keep the old entry and report if the write fails.
5. When merging, write the new entry before deleting the old ones. When done, reply with one sentence only stating how many entries were added, merged and deleted; if nothing changed, output [SILENT].';
`}
