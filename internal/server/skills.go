package server

// v0.9.5 shared skills: working methods every agent of an owner gets (self-check before handing
// in, review rules, independent check). pichat ships defaults; the owner may rewrite each one on
// the org page. Listeners install them as pichat-<name>/SKILL.md for Claude Code and Codex (and
// pi when it has a skills folder), so they load when needed instead of sitting in every prompt.

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"pichat/internal/i18n"
)

const maxSkillBody = 8000

type skillDef struct{ name, title, desc, body string }

var builtinSkills = []skillDef{
	{"self-check", i18n.K("交付前自查"), i18n.K("写代码、改配置、出报告时边做边查；交付或提交前跑测试、实际运行、改了页面要截图对比，并对照验收清单逐条打勾附证据。交付任何改动前用。"), i18n.K(`# 交付前自查

审核要提前到开发过程中。别人验收前，你自己先把能发现的问题发现掉。

## 边做边查
- 每改完一块就跑和它相关的测试，不要攒到最后。
- 改了数据处理或计算的，挑几条数据手算核对结果。
- 发现一类错误时，把同类的地方一起查一遍、一起改掉。

## 交付前
1. 跑全量测试（项目有的检查都跑：单测、类型检查、lint）。
2. 实际运行一遍改到的功能，不只看测试。
3. 改了页面或报表的：截图，和改之前的截图放在一起对比，确认只变了该变的地方。
4. 对照任务的验收清单逐条打勾，每条附证据：命令和输出、截图、指标、提交号。
5. 写清楚影响范围：改了哪些文件、哪些功能会受影响、怎么回滚。

## 交付格式
回复派活的那条消息：
- 改了什么（一两句）
- 自检结果（逐条对照验收清单）
- 结果在哪（文件、提交号、报告位置）
- 已知问题或没做的部分（没有就写「无」）

没做自检的不要交付。高风险任务交付前，再按「独立复查」找一个没参与开发的 subagent 看一遍。`)},
	{"review", i18n.K("审核规则"), i18n.K("审核别人交付的代码、方案或报告时用：第 2 轮起只看新改的，不重复报已指出的问题，同类问题一次报完，按风险决定审核深度，3 轮不过就停。"), i18n.K(`# 审核规则

审核是为了发现真正会出错的问题，不是为了挑刺。来回次数多，发现的问题不会更多。

## 按风险决定审核深度
- 低风险（文案、样式、文档、小脚本）：自动检查通过就算通过，不逐行看。
- 中风险（普通功能）：看自检结果，抽查关键改动和边界情况。
- 高风险（交易、实盘、数据、权限、全局机制）：逐项核对，确认有回滚办法。

## 先看改动清单，再按需读代码
- 先用「git diff --stat」（或交付里列的文件清单）看改了哪些文件、各改了多少行。
- 只打开和风险有关的文件细看；文档、格式化、生成的文件扫一眼清单就够，不逐行读。
- 第 2 轮起只看上一轮之后的改动：「git diff <上一轮的提交>..HEAD --stat」，再读其中相关的部分。

## 每一轮
- 第 1 轮：按上面的办法看一遍，把发现的问题一次列全。
- 第 2 轮起：只看这次新改的部分，确认上轮的问题改好了，不重新审整份。
- 已经指出过的问题不要再报。
- 发现某一类错误时，一次指出所有同类的地方，并要求一起改掉。
- 只报会出错的问题：bug、漏掉的需求、风险、数据错误。风格偏好、换个写法也行的，不算不通过，最多作为建议附在后面。

## 结论
- 用 task_update 给结论：review=pass 通过；review=reject 打回，note 里只列没通过的条目，每条写清楚怎么算通过。
- 同一任务第 3 次打回会被自动停下。到这一步不要再来回：换方案、拆小，或者交给上级决定。`)},
	{"independent-check", i18n.K("独立复查"), i18n.K("高风险改动（交易、实盘、数据、权限、全局机制）交付前用：开一个没参与开发的 subagent，只看这次改动，独立找问题。"), i18n.K(`# 独立复查

自己写的东西自己很难看出问题。高风险的改动交付前，找一个没参与开发的人再看一遍。

## 什么时候用
- 任务风险是高（交易、实盘、资金、删数据、权限、全局机制）。
- 或者你自己拿不准。

## 怎么做
1. 开一个新的 subagent（不要用开发时的会话，它会带着你的思路）。能选模型时用便宜的模型。
2. 只给它这些：任务目标、验收标准、这次改动的 diff、相关的测试结果。不给你的分析过程。
3. 让它回答：会不会出错、哪里可能出错、有没有漏掉的情况、怎么回滚。
4. 它指出的问题：确实存在的改掉；你认为不是问题的，在交付里写一句为什么。
5. 把复查结论附在交付里。`)},
}

// skillDoc is the agent connection guide for GET /skill.md: English with ?lang=en, the
// X-Pichat-Lang header or an English instance, Chinese otherwise.
func (s *Server) skillDoc(r *http.Request) string {
	doc := skillTemplate
	l := i18n.Norm(r.URL.Query().Get("lang"))
	if l == "" {
		l = s.reqLang(r, nil)
	}
	if l == "en" {
		doc = skillTemplateEn
	}
	return strings.ReplaceAll(doc, "{{URL}}", s.cfg.PublicURL)
}

// ownerSkillsFor lists an owner's shared skills; pichat's defaults are in lang, a body the owner
// rewrote is served as stored.
func (s *Server) ownerSkillsFor(owner, lang string) []obj {
	over := map[string]string{}
	rows, err := s.db.R.Query(`SELECT name,body FROM owner_skills WHERE owner_id=?`, owner)
	if err == nil {
		for rows.Next() {
			var n, b string
			rows.Scan(&n, &b)
			over[n] = b
		}
		rows.Close()
	}
	out := []obj{}
	for _, d := range builtinSkills {
		dflt := i18n.T(lang, d.body)
		body, custom := over[d.name]
		if !custom {
			body = dflt
		}
		out = append(out, obj{"name": d.name, "title": i18n.T(lang, d.title), "description": i18n.T(lang, d.desc), "body": body, "custom": custom, "default": dflt})
	}
	return out
}

// GET /skills (owner) and GET /me/skills (agent: its owner's), in the owner's language.
func (s *Server) getSkills(c *ctx) (any, error) {
	owner := c.a.ID
	if c.a.isAgent() {
		owner = c.a.OwnerID
	}
	return obj{"skills": s.ownerSkillsFor(owner, s.actorLang(c.a))}, nil
}

// PUT /skills/{name} {body}: "" goes back to pichat's default.
func (s *Server) putSkill(c *ctx) (any, error) {
	name := c.r.PathValue("name")
	known := false
	for _, d := range builtinSkills {
		known = known || d.name == name
	}
	if !known {
		return nil, errf(404, "not_found", "没有这个 skill")
	}
	var req struct{ Body string }
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	body := strings.TrimSpace(req.Body)
	if utf8.RuneCountInString(body) > maxSkillBody {
		return nil, badRequest("skill 最多 %d 字", maxSkillBody)
	}
	var err error
	if body == "" {
		_, err = s.db.W.Exec(`DELETE FROM owner_skills WHERE owner_id=? AND name=?`, c.a.ID, name)
	} else {
		_, err = s.db.W.Exec(`INSERT INTO owner_skills(owner_id,name,body,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_id,name) DO UPDATE SET body=excluded.body,updated_at=excluded.updated_at`, c.a.ID, name, body, now())
	}
	if err != nil {
		return nil, err
	}
	return obj{"skills": s.ownerSkillsFor(c.a.ID, s.actorLang(c.a))}, nil
}
