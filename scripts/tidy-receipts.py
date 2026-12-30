"""Read the latest per-agent nightly handoff since a UTC epoch in milliseconds.

Reports counts and runtime names only. No text or account identifiers leave
SQLite. An idle schedule or a missing receipt is never counted as success.
"""
import argparse
import json
from pathlib import Path
import sqlite3


def report(db, since):
    has_purpose = any(row[1] == 'purpose' for row in db.execute('PRAGMA table_info(bot_memories)'))
    schedules = db.execute("""
        SELECT s.id,s.agent_id,s.group_id,p.runtime_name,s.enabled,s.skip_idle
        FROM agent_schedules s JOIN principals p ON p.id=s.agent_id
        WHERE s.name IN ('整理记忆','Tidy memory') AND p.disabled=0
          AND p.deleted_at IS NULL AND p.successor_id IS NULL ORDER BY p.runtime_name
    """)
    for sid, agent, group, name, enabled, skip_idle in schedules:
        row = {'agent': name, 'status': 'idle_or_not_due' if skip_idle else 'not_observed'}
        event = db.execute("""
            SELECT seq,created_at FROM messages WHERE group_id=? AND kind='system'
             AND created_at>=? AND json_extract(meta,'$.type')='schedule'
             AND json_extract(meta,'$.resetAfter')=1 AND json_extract(meta,'$.agentId')=?
             AND json_extract(meta,'$.scheduleId')=? ORDER BY seq DESC LIMIT 1
        """, (group,since,agent,sid)).fetchone()
        if not enabled:
            row['status'] = 'disabled'
        elif event:
            seq, at = event
            row['at_ms'] = at
            row['status'] = 'unconfirmed'
            run = db.execute("""
                SELECT created_at,ok,instr(' '||detail||' ',' tidy_handoff=verified ')>0
                FROM runs WHERE agent_id=? AND group_id=? AND created_at>=?
                  AND instr(' '||detail||' ',?)>0 ORDER BY created_at DESC LIMIT 1
            """, (agent,group,at,f' tidy_seq={seq} ')).fetchone()
            if run:
                end, ok, verified = run
                handoffs, copies = db.execute("""
                    SELECT count(*) FILTER (WHERE
                       (trim(content) LIKE '交接：_%' OR trim(content) LIKE '交接:_%'
                        OR trim(content) LIKE 'Hand-off:_%' OR trim(content) LIKE 'Hand-off：_%')),
                       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM project_memories m
                        WHERE trim(m.content)=trim(b.content)))
                    FROM bot_memories b WHERE agent_id=? AND source='agent'
                      AND created_at BETWEEN ? AND ?
                """, (agent,at,end)).fetchone()
                row.update(new_handoffs=handoffs, exact_project_copies=copies)
                where = "purpose='handoff'" if has_purpose else """(
                    trim(content) LIKE '交接：_%' OR trim(content) LIKE '交接:_%'
                    OR trim(content) LIKE 'Hand-off:_%' OR trim(content) LIKE 'Hand-off：_%')"""
                total, current = db.execute(
                    "SELECT count(*),count(*) FILTER (WHERE created_at BETWEEN ? AND ?) "
                    "FROM bot_memories WHERE agent_id=? AND source='agent' AND " + where,
                    (at, end, agent)).fetchone()
                row['active_handoffs'] = total
                if not ok:
                    row['status'] = 'failed'
                elif copies:
                    row['status'] = 'check_project_copy'
                elif total > 1:
                    row['status'] = 'multiple_active_handoffs'
                elif verified and not current:
                    row['status'] = 'handoff_missing'
                elif verified:
                    row['status'] = 'verified' if handoffs == 1 else (
                        'handoff_missing' if not handoffs else 'multiple_new_handoffs')
        yield row


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('database', type=Path)
    parser.add_argument('--since-ms', type=int, required=True)
    args = parser.parse_args()
    conn = sqlite3.connect(args.database.resolve(strict=True).as_uri() + '?mode=ro', uri=True)
    try:
        conn.execute('PRAGMA query_only=ON')
        conn.execute('BEGIN')
        print(json.dumps(list(report(conn, args.since_ms)), indent=2))
    finally:
        conn.close()
