"""Run with python3 scripts/tidy-receipts.test.py. Synthetic data only."""
from pathlib import Path
import json
import sqlite3
import subprocess
import sys
import tempfile
import unittest


class TidyReceipts(unittest.TestCase):
    def test_link_by_agent_group_schedule_and_message(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "example.db"
            db = sqlite3.connect(path)
            db.executescript("""
                CREATE TABLE agent_schedules(id, agent_id, group_id, name, enabled, next_at, skip_idle, last_at, created_at);
                CREATE TABLE messages(group_id, seq, created_at, kind, meta);
                CREATE TABLE runs(agent_id,group_id,created_at,ok,detail);
                CREATE TABLE bot_memories(agent_id,content,source,created_at);
                CREATE TABLE project_memories(content);
                CREATE TABLE principals(id,runtime_name,disabled,deleted_at,successor_id);
                INSERT INTO project_memories VALUES ('secret project text');
            """)
            for agent in ('ok', 'stale', 'failed', 'pending', 'disabled', 'skip', 'unconfirmed', 'unrelated', 'duplicate','two'):
                db.execute("INSERT INTO principals VALUES (?,?,0,NULL,NULL)", (agent, agent))
                db.execute("INSERT INTO agent_schedules VALUES (?,?,'dm','整理记忆',?,5000,1,900,100)",
                           (agent,agent,agent!='disabled'))
                if agent in ('disabled','skip'):
                    continue
                meta = json.dumps(dict(type='schedule',agentId=agent,scheduleId=agent,resetAfter=True))
                db.execute("INSERT INTO messages VALUES ('dm',12,2000,'system',?)", (meta,))
                if agent in ('pending',):
                    continue
                flag = 'unconfirmed' if agent == 'unconfirmed' else 'verified'
                seq = 13 if agent == 'unrelated' else 12
                db.execute("INSERT INTO runs VALUES (?,'dm',2400,?,?)",
                           (agent,agent!='failed',f'tidy_handoff={flag} tidy_seq={seq}'))
                db.execute("INSERT INTO bot_memories VALUES (?, '交接：secret task text', 'agent', ?)",
                           (agent, 1000 if agent=='stale' else 2200))
                if agent=='duplicate':
                    db.execute("INSERT INTO bot_memories VALUES (?, 'secret project text','agent',2300)", (agent,))
                if agent=='two':
                    db.execute("INSERT INTO bot_memories VALUES (?, '交接：secret stale','agent',900)", (agent,))
            db.commit()
            db.close()
            before = path.read_bytes()
            text = subprocess.check_output([sys.executable,Path(__file__).with_name('tidy-receipts.py'),
                path, '--since-ms','1500'],text=True)
            self.assertNotIn('secret',text)
            self.assertEqual(before,path.read_bytes())
            report = json.loads(text)
            self.assertEqual({r['agent']:r['status'] for r in report}, {
                'disabled':'disabled', 'ok':'verified', 'failed':'failed', 'pending':'unconfirmed',
                'stale':'handoff_missing', 'skip':'idle_or_not_due','unrelated':'unconfirmed',
                'unconfirmed':'unconfirmed', 'duplicate':'check_project_copy',
                'two': 'multiple_active_handoffs',
            })


if __name__=='__main__':
    unittest.main()
