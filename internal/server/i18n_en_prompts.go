package server

import "pichat/internal/i18n"

// English versions of server text (prompts area), keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
		// shared skill self-check
		"交付前自查": "Self-check before handing in",
		"写代码、改配置、出报告时边做边查；交付或提交前跑测试、实际运行、改了页面要截图对比，并对照验收清单逐条打勾附证据。交付任何改动前用。": "Check as you go while writing code, changing config or writing reports; before handing in or committing, run the tests, actually run it, take before/after screenshots if you changed a page, and tick off the acceptance checklist item by item with evidence. Use before handing in any change.",
		`# 交付前自查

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

没做自检的不要交付。高风险任务交付前，再按「独立复查」找一个没参与开发的 subagent 看一遍。`: `# Self-check before handing in

Move review into development. Before anyone else checks your work, find the problems you can find yourself.

## Check as you go
- After each piece you change, run the tests related to it; don't save them all for the end.
- If you changed data processing or calculations, pick a few records and check the results by hand.
- When you find one kind of error, check every similar place and fix them all together.

## Before handing in
1. Run the full test suite (every check the project has: unit tests, type checks, lint).
2. Actually run the features you changed, not just the tests.
3. If you changed a page or report: take a screenshot and compare it side by side with one from before the change, to confirm only what should change did.
4. Tick off the task's acceptance checklist item by item, with evidence for each: command and output, screenshot, metric, commit id.
5. State the scope of impact clearly: which files changed, which features are affected, how to roll back.

## Hand-in format
Reply to the message that assigned the work:
- What changed (a sentence or two)
- Self-check results (item by item against the acceptance checklist)
- Where the results are (files, commit id, report location)
- Known problems or parts not done (write "None" if there are none)

Don't hand in without a self-check. For a high-risk task, before handing in, also follow "Independent check" and have a subagent that took no part in the development look it over.`,
		// shared skill review
		"审核规则": "Review rules",
		"审核别人交付的代码、方案或报告时用：第 2 轮起只看新改的，不重复报已指出的问题，同类问题一次报完，按风险决定审核深度，3 轮不过就停。": "Use when reviewing code, plans or reports someone else handed in: from round 2 on look only at what changed, don't repeat issues already raised, report all issues of one kind at once, set review depth by risk, stop after 3 failed rounds.",
		`# 审核规则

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
- 同一任务第 3 次打回会被自动停下。到这一步不要再来回：换方案、拆小，或者交给上级决定。`: `# Review rules

Review is for finding problems that will really go wrong, not for nitpicking. More rounds back and forth don't find more problems.

## Set review depth by risk
- Low risk (copy, styling, docs, small scripts): passing the automatic checks counts as a pass; don't read line by line.
- Medium risk (ordinary features): look at the self-check results, spot-check the key changes and edge cases.
- High risk (trading, live trading, data, permissions, global mechanisms): check item by item, and confirm there is a way to roll back.

## Look at the list of changes first, then read code as needed
- First use "git diff --stat" (or the file list in the hand-in) to see which files changed and how many lines each.
- Open only the files that matter for the risk; for docs, formatting and generated files a glance at the list is enough, don't read them line by line.
- From round 2 on, look only at changes since the previous round: "git diff <previous round's commit>..HEAD --stat", then read the relevant parts.

## Each round
- Round 1: go through it as above and list every problem found at once.
- From round 2 on: look only at what was newly changed, confirm last round's problems are fixed, don't re-review the whole thing.
- Don't report problems that were already raised.
- When you find one kind of error, point out every place with the same kind at once, and ask for them to be fixed together.
- Report only problems that will go wrong: bugs, missed requirements, risks, data errors. Style preferences and "it could also be written another way" don't count as a fail; at most add them at the end as suggestions.

## Verdict
- Give the verdict with task_update: review=pass to pass; review=reject to send it back, listing in note only the items that failed, each with what counts as passing.
- The 3rd rejection of the same task stops it automatically. At that point don't go back and forth again: change the approach, split it smaller, or hand it to the boss to decide.`,
		// shared skill independent-check
		"独立复查": "Independent check",
		"高风险改动（交易、实盘、数据、权限、全局机制）交付前用：开一个没参与开发的 subagent，只看这次改动，独立找问题。": "Use before handing in a high-risk change (trading, live trading, data, permissions, global mechanisms): start a subagent that took no part in the development, have it look only at this change and find problems independently.",
		`# 独立复查

自己写的东西自己很难看出问题。高风险的改动交付前，找一个没参与开发的人再看一遍。

## 什么时候用
- 任务风险是高（交易、实盘、资金、删数据、权限、全局机制）。
- 或者你自己拿不准。

## 怎么做
1. 开一个新的 subagent（不要用开发时的会话，它会带着你的思路）。能选模型时用便宜的模型。
2. 只给它这些：任务目标、验收标准、这次改动的 diff、相关的测试结果。不给你的分析过程。
3. 让它回答：会不会出错、哪里可能出错、有没有漏掉的情况、怎么回滚。
4. 它指出的问题：确实存在的改掉；你认为不是问题的，在交付里写一句为什么。
5. 把复查结论附在交付里。`: `# Independent check

It's hard to see the problems in what you wrote yourself. Before handing in a high-risk change, have someone who took no part in the development look it over.

## When to use it
- The task's risk is high (trading, live trading, funds, deleting data, permissions, global mechanisms).
- Or you aren't sure yourself.

## How
1. Start a new subagent (don't use the development session, it carries your line of thinking). If you can choose the model, use a cheap one.
2. Give it only: the task goal, the acceptance criteria, the diff of this change, the relevant test results. Don't give it your analysis.
3. Have it answer: will it go wrong, where could it go wrong, are there cases that were missed, how to roll back.
4. Problems it points out: fix the ones that are real; for ones you think aren't problems, write a sentence in the hand-in saying why.
5. Attach the check's conclusion to the hand-in.`,
		"没有这个 skill":    "no such skill",
		"skill 最多 %d 字": "a skill can be at most %d characters",
	})
}
