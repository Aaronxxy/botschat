// Run: node --test src/lib/workstream.test.mjs (Node 22.18+ strips the TypeScript types).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { normalizeTask } from './tasks.ts'
import {
  buildWorkstreams,
  currentStep,
  elapsed,
  eventLabel,
  eventText,
  parseDeps,
  parseNoteSections,
  parsePrefix,
  parseProgress,
} from './workstream.ts'

const DAY = 86_400_000
const base = Date.UTC(2024, 4, 6)
const at = (day, hh = 0, mm = 0) => base + day * DAY + hh * 3_600_000 + mm * 60_000

let n = 0
const mk = (title, o = {}) => {
  const created = o.created ?? at(2, 8, 0)
  const updated = o.updated ?? o.done ?? created
  return normalizeTask({
    id: o.id ?? `t_${++n}`,
    groupId: 'g1',
    groupName: '研发',
    title,
    note: o.note ?? '',
    status: o.status ?? 'todo',
    assignee: { id: o.who ?? 'a1', name: (o.who ?? 'a1').toUpperCase(), kind: 'agent' },
    createdAt: created,
    updatedAt: updated,
    doneAt: o.done ?? null,
    reviewRounds: o.reviewRounds ?? 0,
    progress: o.progress ?? '',
    progressAt: o.progress ? updated : 0,
  })
}

const ev = (kind, taskId, time, extra = {}) => ({ at: time, day: 0, kind, groupId: 'g1', title: '', actorId: 'a1', laneId: 'a1', taskId, ...extra })

// The fixture from the specification: one real line with an item of parallel/sequential steps and
// a dependency, one line that only has 2/3-segment tasks, one plain title, and an English team.
const lineTask = mk('【N8优化】N8 策略优化（目标待写）', {
  status: 'doing',
  created: at(0, 8),
  note: '说明：把 N8 优化收敛到可验证的改动\n总结：结算出口先合入，作废功能随后。',
})
const itemTask = mk('【N8优化·研究账本】给卡死的尝试留结算出口，并把作废功能合进主干', { status: 'doing', created: at(2, 8, 5) })
const dev = mk('【N8优化·研究账本·结算出口开发】…', { status: 'done', created: at(2, 8, 9), done: at(2, 12, 9), progress: '【卡住】开发：中途卡过一次' })
const audit = mk('【N8优化·研究账本·结算出口审计】…', { status: 'done', created: at(2, 13, 9), done: at(2, 15, 9), progress: '【正常】审核：过' })
const fwtest = mk('【N8优化·研究账本·结算出口框架测试】…', { status: 'done', created: at(2, 13, 9), done: at(2, 15, 39), progress: '【正常】测试：过' })
const merge = mk('【N8优化·研究账本·结算出口合入】…', { id: 't_merge', status: 'doing', created: at(2, 14, 30), progress: '【正常】合入：等验收' })
const fix = mk('【N8优化·研究账本·作废合入修复】…', { status: 'todo', created: at(2, 10, 24), note: '依赖：t_merge', progress: '【有风险】修复：作废功能合不进去' })
const bench1 = mk('【三策略对比·R30移植·对拍基准开发】…', { status: 'blocked', created: at(1, 9) })
const bench2 = mk('【三策略对比·R30移植·对拍基准开发】…', { status: 'doing', created: at(1, 10), reviewRounds: 1 })
const orphanStep = mk('【主干合入·终审·x】…', { status: 'doing', created: at(1, 11) })
const loose = mk('## 派活 m1-abc', { status: 'doing', created: at(1, 12) })
const perfLine = mk('[Perf] …', { status: 'doing', created: at(1, 13) })
const perfStep = mk('[Perf / cache-fix / review] …', { status: 'doing', created: at(1, 13, 30), progress: '[At risk] review: half done' })

const tasks = [lineTask, itemTask, dev, audit, fwtest, merge, fix, bench1, bench2, orphanStep, loose, perfLine, perfStep]
const events = [
  ev('progress', 't_merge', at(2, 15, 30), { detail: '【正常】★提交：结算出口合入主干，等验收' }),
  ev('asked', 't_merge', at(2, 16), { title: '批准合入吗', seq: 42 }),
  ev('asked', fix.id, at(2, 16, 30), { title: '要拆吗', seq: 43 }),
  ev('answered', fix.id, at(2, 17), { title: '要拆吗', detail: '拆', actorId: 'u1', seq: 44 }),
]
const now = at(3, 12)
const ws = buildWorkstreams(tasks, events, now)
const line = (name) => ws.lines.find((l) => l.name === name)

test('groups tasks into lines, items and steps, and lays the steps out by column', () => {
  const n8 = line('N8优化')
  assert.ok(n8, 'the N8 line')
  assert.equal(n8.items.length, 1)
  const item = n8.items[0]
  assert.equal(item.name, '研究账本')
  // Parallel steps share a column; the dependent one comes after the step it depends on.
  assert.deepEqual(
    item.columns.map((c) => c.map((s) => s.name)),
    [['结算出口开发'], ['结算出口审计', '结算出口框架测试', '结算出口合入'], ['作废合入修复']],
  )
  const fixStep = item.steps.find((s) => s.name === '作废合入修复')
  assert.deepEqual(fixStep.deps, ['t_merge'])
  assert.equal(item.done, 3) // 开发 / 审计 / 框架测试
  assert.equal(item.total, 5)
  assert.equal(currentStep(item)?.name, '结算出口合入')
  // The line carries its own title and note.
  assert.equal(n8.rest, 'N8 策略优化（目标待写）')
  assert.equal(n8.summary, '结算出口先合入，作废功能随后。')
  assert.equal(n8.goal, 'N8 策略优化（目标待写）')
})

test('rolls health up from progress, ignoring finished work', () => {
  const n8 = line('N8优化')
  const item = n8.items[0]
  // 开发 was once blocked but is done; 作废合入修复 is at risk.
  assert.equal(item.health, 'risk')
  assert.equal(n8.health, 'risk')
  // A blocked, unfinished step drags the item and the line down.
  const blocked = mk('【N8优化·研究账本·作废合入修复】…', { status: 'blocked', created: at(2, 18) })
  const ws2 = buildWorkstreams(
    tasks.map((t) => (t.id === fix.id ? blocked : t)),
    events,
    now,
  )
  const item2 = ws2.lines.find((l) => l.name === 'N8优化').items[0]
  assert.equal(item2.health, 'blocked')
  assert.equal(ws2.lines.find((l) => l.name === 'N8优化').health, 'blocked')
  assert.equal(ws2.lines.find((l) => l.name === 'N8优化').counts.blocked, 1)
})

test('picks milestones and open decisions out of the events', () => {
  const n8 = line('N8优化')
  assert.equal(n8.lastMilestone?.text, '结算出口合入主干，等验收')
  assert.equal(n8.lastMilestone?.at, at(2, 15, 30))
  assert.equal(n8.counts.needsDecision, 1)
  assert.deepEqual(n8.decisions.map((d) => [d.seq, d.title]), [[42, '批准合入吗']])
  // Without events the task's own progress still gives a milestone.
  const only = mk('【L】line', { status: 'doing', created: at(1, 8), progress: '★提交：第一步' })
  const ws3 = buildWorkstreams([only], [], now)
  assert.equal(ws3.lines[0].lastMilestone?.text, '第一步')
})

test('separates unknown lines from unclassified tasks', () => {
  assert.deepEqual(ws.unknown.map((u) => u.name).sort(), ['三策略对比', '主干合入'].sort())
  const bench = ws.unknown.find((u) => u.name === '三策略对比')
  assert.equal(bench.tasks.length, 2)
  assert.ok(ws.unclassified.some((t) => t.title.startsWith('## 派活')))
  assert.ok(!ws.lines.some((l) => l.name === '三策略对比' || l.name === '主干合入'))
  // A line with only a 1-segment task is a line, with no items yet.
  assert.deepEqual(line('Perf').items.map((i) => i.name), ['cache-fix'])
})

test('flags a stale goal when new items appear under an old note', () => {
  assert.equal(line('N8优化').staleGoal, true)
  const fresh = mk('【N8优化】N8 策略优化', { status: 'doing', created: at(0, 8), updated: at(3, 11) })
  const ws2 = buildWorkstreams(tasks.map((t) => (t.id === lineTask.id ? fresh : t)), events, now)
  assert.equal(ws2.lines.find((l) => l.name === 'N8优化').staleGoal, false)
})

test('a step name used twice is another round', () => {
  const l = mk('【L】line', { status: 'doing', created: at(1, 8) })
  const i = mk('【L·I】item', { status: 'doing', created: at(1, 9) })
  const r1 = mk('【L·I·S】step', { status: 'done', created: at(1, 10), done: at(1, 11), reviewRounds: 0 })
  const r2 = mk('【L·I·S】step', { status: 'doing', created: at(1, 12), reviewRounds: 1 })
  const ws2 = buildWorkstreams([l, i, r1, r2], [], now)
  const step = ws2.lines[0].items[0].steps[0]
  assert.equal(step.round, 2)
  assert.equal(step.rounds.length, 2)
  assert.equal(step.rejects, 1)
  assert.equal(step.current.id, r2.id)
  assert.equal(eventLabel({ kind: 'rejected' }, 2), '打回第 2 轮')
  assert.equal(elapsed(step, at(1, 17)), '7h') // from the first round's start
})

test('parses the title prefix', () => {
  assert.deepEqual(parsePrefix('【N8优化·研究账本】给卡死的尝试留结算出口'), { segs: ['N8优化', '研究账本'], rest: '给卡死的尝试留结算出口' })
  assert.deepEqual(parsePrefix('[Perf / cache-fix / review] ...'), { segs: ['Perf', 'cache-fix', 'review'], rest: '...' })
  assert.deepEqual(parsePrefix('【 A ・ B 】 x'), { segs: ['A', 'B'], rest: 'x' })
  assert.deepEqual(parsePrefix('[A]x'), { segs: ['A'], rest: 'x' })
  for (const bad of ['普通任务', '【A·B·C·D】x', `【${'长'.repeat(33)}】x`, '【A]x', '[A】x', '【】x', '## 派活 m1-abc', '【A']) {
    assert.equal(parsePrefix(bad), null, bad)
  }
})

test('parses a progress line', () => {
  assert.deepEqual(parseProgress('【正常】★提交：第一步'), { health: 'ok', milestone: true, goalChange: false, action: 'submit', label: '提交', text: '第一步' })
  const en = parseProgress('[At Risk] ◆Audit: checked the ledger')
  assert.equal(en.health, 'risk')
  assert.equal(en.goalChange, true)
  assert.equal(en.action, 'review')
  assert.equal(en.text, 'checked the ledger')
  assert.equal(parseProgress('【有风险】审计：过').action, 'review')
  // Words outside the vocabulary stay as written, with no colour.
  const odd = parseProgress('【卡住】没词表：照原样显示')
  assert.equal(odd.health, 'blocked')
  assert.equal(odd.action, null)
  assert.equal(odd.label, '没词表')
  assert.equal(odd.text, '照原样显示')
  // Plain text: no tags, no action.
  assert.deepEqual(parseProgress('随便写一句'), { health: null, milestone: false, goalChange: false, action: null, label: '', text: '随便写一句' })
})

test('parses the four note sections and the dependencies', () => {
  const s = parseNoteSections('其余记录\n说明：做什么\n第二行\n总结：结果\n重点：要点一\n重点：要点二\n产物：out.csv')
  assert.equal(s.context, '做什么\n第二行')
  assert.equal(s.summary, '结果')
  assert.equal(s.highlights, '要点一\n要点二')
  assert.equal(s.artifacts, 'out.csv')
  assert.equal(s.records, '其余记录')
  const en = parseNoteSections('Context: what\nSummary: how it went\nArtifacts: a.log')
  assert.equal(en.context, 'what')
  assert.equal(en.summary, 'how it went')
  assert.equal(en.artifacts, 'a.log')
  assert.deepEqual(parseDeps('依赖：t_a, t_b\n别的'), ['t_a', 't_b'])
  assert.deepEqual(parseDeps('Depends: t_c'), ['t_c'])
  assert.deepEqual(parseDeps('没有依赖'), [])
})

test('timeline labels for progress and decisions', () => {
  assert.equal(eventLabel({ kind: 'progress', detail: '★提交：第一步' }), '★里程碑')
  assert.equal(eventLabel({ kind: 'progress', detail: '◆目标变更' }), '◆目标变更')
  assert.equal(eventLabel({ kind: 'progress', detail: '【正常】审计：过' }), '审核')
  assert.equal(eventLabel({ kind: 'progress', detail: '随便一句' }), '进展')
  assert.equal(eventLabel({ kind: 'asked' }), '审批申请')
  assert.equal(eventLabel({ kind: 'status', status: 'blocked' }), '卡住')
  assert.equal(eventText({ kind: 'progress', detail: '【正常】★提交：第一步' }), '第一步')
  assert.equal(eventText({ kind: 'progress', detail: '[At risk] fix: retried' }), 'retried')
})

test('a long-running unfinished step does not pull later sequential work into its column', () => {
  // 因子开发 never finishes; 对拍基准开发 → 对拍基准审计 alternate for two rounds next to it.
  const f = mk('【L·I·因子开发】…', { status: 'doing', created: at(1, 8) })
  const b1 = mk('【L·I·对拍基准开发】…', { status: 'done', created: at(1, 9), done: at(1, 10) })
  const a1 = mk('【L·I·对拍基准审计】…', { status: 'done', created: at(1, 11), done: at(1, 12) })
  const b2 = mk('【L·I·对拍基准开发】…', { status: 'blocked', created: at(1, 13) })
  const a2 = mk('【L·I·对拍基准审计】…', { status: 'todo', created: at(1, 14) })
  const w = buildWorkstreams([mk('【L】…'), f, b1, a1, b2, a2], [], at(2, 0))
  const item = w.lines.find((l) => l.name === 'L').items[0]
  assert.deepEqual(
    item.columns.map((c) => c.map((s) => s.name)),
    [['因子开发', '对拍基准开发'], ['对拍基准审计']],
  )
  assert.equal(item.steps.find((s) => s.name === '对拍基准开发').round, 2)
})
