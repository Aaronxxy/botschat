package server

// Fork-local: closing a background job whose process is gone.
//
// A job reports its own end with the secret it got at start. When its wrapper process dies
// without reporting (kill -9, out of memory, a reboot, or an agent stopping work by killing every
// process under a directory), the job stayed "running" until its timeout (a day by default, a
// week while queued), and the pages showed it as running all that time. The agent's listener on
// the same machine checks the jobs it started there and reports those whose wrapper is gone.

// POST /jobs/{id}/gone {tail?}: the calling agent's own running job has no process any more.
// (GET /jobs lists running jobs first, so the listener sees every one of them: fork-local.)
func (s *Server) jobGone(c *ctx) (any, error) {
	if !c.a.isAgent() {
		return nil, errForbidden()
	}
	var r struct {
		Tail string `json:"tail"`
	}
	if err := c.decode(&r); err != nil {
		return nil, err
	}
	id := c.r.PathValue("id")
	var agent, status, gid string
	if err := s.db.R.QueryRow(`SELECT agent_id,status,group_id FROM jobs WHERE id=?`, id).Scan(&agent, &status, &gid); err != nil || agent != c.a.ID || !c.a.canGroup(gid) {
		return nil, errf(404, "not_found", "没有这个后台任务")
	}
	if status != "running" {
		return obj{"status": status, "duplicate": true}, nil
	}
	if err := s.endJob(id, "gone", nil, truncRunes(r.Tail, 8000), s.t("它没有回报结果就消失了，可能被 kill -9、因内存不足被系统结束，或机器重启了。")); err != nil {
		return nil, err
	}
	return obj{"status": "lost"}, nil
}
