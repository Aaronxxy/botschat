package server

// v0.9.0 organisation: an agent can batch the wakes other agents cause (wake_batch_min) and limit
// which agents may wake it (wake_from = "chain": people, the bots it works for and its own helpers).
// Held or not-yet-due @s stay in the agent's inbox; the inbox hides them until they are due, so
// the listener's periodic inbox check doesn't run them early.

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const maxWakeBatchMin = 120

type wakePolicy struct {
	batch time.Duration
	chain map[string]bool // nil: anyone may wake it
}

func (s *Server) wakePolicy(agent string) wakePolicy {
	var batch int
	var from string
	s.db.R.QueryRow(`SELECT wake_batch_min,wake_from FROM principals WHERE id=?`, agent).Scan(&batch, &from)
	p := wakePolicy{batch: time.Duration(batch) * time.Minute}
	if from == "chain" {
		p.chain = map[string]bool{}
		ids, _ := scanStrings(s.db.R.Query(`SELECT bot_id FROM bot_helpers WHERE helper_id=? UNION SELECT helper_id FROM bot_helpers WHERE bot_id=?`, agent, agent))
		for _, id := range ids {
			p.chain[id] = true
		}
	}
	return p
}

// allows: whether an agent's message may wake this agent.
func (p wakePolicy) allows(agentAuthor string) bool { return p.chain == nil || p.chain[agentAuthor] }

// delayFor: people wake at once; other agents' @s and deliveries wait for the batch.
func (p wakePolicy) delayFor(author *actor, def time.Duration) time.Duration {
	if author.isAgent() && p.batch > 0 {
		return p.batch
	}
	return def
}

// held: a mention of this agent the inbox doesn't count (yet).
func (p wakePolicy) held(authorID, authorKind string, at int64) bool {
	if authorKind != "agent" {
		return false
	}
	if !p.allows(authorID) {
		return true
	}
	return p.batch > 0 && time.Since(time.UnixMilli(at)) < p.batch
}

// heldMentions: per group, how many of the agent's unread mentions and replies are held.
func (s *Server) heldMentions(agent string) (map[string][2]int64, error) {
	p := s.wakePolicy(agent)
	if p.batch == 0 && p.chain == nil {
		return nil, nil
	}
	rows, err := s.db.R.Query(`SELECT t.group_id,t.reason,COALESCE(x.author_id,''),COALESCE(a.kind,''),x.created_at FROM mentions t
		JOIN members m ON m.group_id=t.group_id AND m.principal_id=t.target_id
		JOIN messages x ON x.group_id=t.group_id AND x.seq=t.seq LEFT JOIN principals a ON a.id=x.author_id
		WHERE t.target_id=? AND t.seq>m.last_read_seq`, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]int64{}
	for rows.Next() {
		var gid, reason, author, kind string
		var at int64
		if err := rows.Scan(&gid, &reason, &author, &kind, &at); err != nil {
			return nil, err
		}
		if !p.held(author, kind, at) {
			continue
		}
		c := out[gid]
		if reason == "reply" {
			c[1]++
		} else if reason != "dm" || kind == "agent" {
			c[0]++
		}
		out[gid] = c
	}
	return out, rows.Err()
}

func (s *Server) setWakeRules(id string, batch *int, from *string) error {
	if batch != nil {
		if *batch < 0 || *batch > maxWakeBatchMin {
			return badRequest("合并唤醒的间隔 0 到 %d 分钟（0 = 立刻叫醒）", maxWakeBatchMin)
		}
		if _, err := s.db.W.Exec(`UPDATE principals SET wake_batch_min=? WHERE id=?`, *batch, id); err != nil {
			return err
		}
	}
	if from != nil {
		if *from != "" && *from != "chain" {
			return badRequest("wakeFrom 只能是空（谁都能叫醒）或 chain（只有人、上级和手下）")
		}
		if _, err := s.db.W.Exec(`UPDATE principals SET wake_from=? WHERE id=?`, *from, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) wakeRules(id string) (int, string) {
	var batch int
	var from sql.NullString
	s.db.R.QueryRow(`SELECT wake_batch_min,wake_from FROM principals WHERE id=?`, id).Scan(&batch, &from)
	return batch, from.String
}

// ---- team_report (v0.9.0): the facts for a daily report, so a CEO doesn't read raw chat ----

// teamOf: the agent and everyone below it (its helpers, their helpers ...), breadth-first.
func (s *Server) teamOf(agent string) []string {
	out, seen := []string{agent}, map[string]bool{agent: true}
	for i := 0; i < len(out) && len(out) < 50; i++ {
		ids, _ := scanStrings(s.db.R.Query(`SELECT helper_id FROM bot_helpers WHERE bot_id=?`, out[i]))
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

func (s *Server) toolTeamReport(a *actor, args toolArgs) obj {
	if err := opsAllowed(a); err != nil {
		return toolErrFrom(err)
	}
	hours := int(args.Hours)
	if hours <= 0 || hours > 7*24 {
		hours = 24
	}
	since := time.Now().Add(-time.Duration(hours) * time.Hour).UnixMilli()
	team := s.teamOf(a.ID)
	var b strings.Builder
	fmt.Fprintf(&b, "团队报告：最近 %d 小时（%s 起），你和你下面的 %d 个 agent。\n", hours, time.UnixMilli(since).In(s.loc).Format("01-02 15:04"), len(team)-1)
	var tokens int64
	for _, id := range team {
		var name string
		s.db.R.QueryRow(`SELECT display_name FROM principals WHERE id=?`, id).Scan(&name)
		var runs, failed int
		var tok int64
		s.db.R.QueryRow(`SELECT COUNT(*),COALESCE(SUM(ok=0),0),COALESCE(SUM(input_tokens+output_tokens+cache_tokens),0) FROM runs WHERE agent_id=? AND created_at>=?`, id, since).Scan(&runs, &failed, &tok)
		tokens += tok
		fmt.Fprintf(&b, "\n## %s：运行 %d 次（失败 %d），%d token\n", name, runs, failed, tok)
		ts, err := scanTasks(s.db.R.Query(taskSelect+` WHERE t.assignee_id=? AND (t.status IN ('doing','blocked','todo') OR t.done_at>=?)`+taskOrder+` LIMIT 30`, id, since))
		if err != nil {
			continue
		}
		for _, t := range ts {
			label := map[string]string{"done": "完成", "doing": "在做", "blocked": "卡住", "todo": "待办"}[t.Status]
			line := fmt.Sprintf("- [%s] %s（%s）", label, t.Title, t.GroupName)
			if t.Status == "blocked" && t.Note != "" {
				line += "：" + truncRunes(strings.ReplaceAll(t.Note, "\n", " "), 120)
			}
			b.WriteString(line + "\n")
		}
		if len(ts) == 0 {
			b.WriteString("- 没有任务\n")
		}
	}
	fmt.Fprintf(&b, "\n合计 %d token。任务以看板为准；完成的只算这段时间里标 done 的。", tokens)
	return toolText(b.String())
}
