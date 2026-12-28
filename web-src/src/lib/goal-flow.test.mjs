import test from 'node:test'
import assert from 'node:assert/strict'
import { progressPath, taskBranches } from './goal-flow.ts'

const day = 86400000
const goal = { id:'owner', title:'First edition', goal:'Publish', status:'doing', createdAt:1, progress:'Proof ready', progressAt:5.5*day, checkpoint:'' }
const flow = { completed:'Draft approved', current:'Editing 5/8', next:'Proof', concern:'Missing diagrams' }

test('current phase comes from the owner report, never a sample of old messages', () => {
  const history = [{ taskId:goal.id, kind:'progress', detail:'Obsolete version', at:day }]
  const f = progressPath({...goal, flow, history, checkpoint:'Two readers approve'})
  assert.deepEqual(f.stages.map(s=>[s.kind,s.body]), [['completed','Draft approved'],['current','Editing 5/8'],['next','Proof']])
  assert.equal(f.check,'Two readers approve')
  assert.equal(f.issue.text,'Missing diagrams')
  assert.equal(f.issue.kind,'concern')
  assert.ok(!JSON.stringify(f).includes('Obsolete'))
})

test('a reminder, old scope and a high approval tier never imply a step, check or blockage', () => {
  const g = {...goal,checkAt:12345,notice:{kind:'risk',text:goal.title,taskId:goal.id}}
  const f = progressPath(g)
  assert.equal(f.stages.length,0)
  assert.equal(f.check,'')
  assert.equal(f.issue,undefined)
  assert.equal(f.excerpt,goal.progress)
  assert.equal(progressPath({...g,progressOutdated:true}).excerpt,'')
  assert.equal(progressPath({...g,progress:''}).excerpt,'')
})

test('legacy evidence is quoted once, keeps measurements and isolates an explicit risk tag', () => {
  const marked = progressPath({...goal,progress:'◆目标变更：覆盖所有版本。【有风险】测试：新路径 10.2 秒，旧版 7.3 秒；明天复测'})
  assert.equal(marked.excerpt,'测试')
  assert.equal(marked.issue.text,'新路径 10.2 秒，旧版 7.3 秒')
  assert.equal(marked.issue.kind,'concern')
  const raw = progressPath({...goal,progress:'Review done. Checking photos 12/35, new feedback on page 2. Later discussion.'})
  assert.match(raw.excerpt,/12\/35/)
  assert.ok(raw.excerpt.length < 60)
  assert.equal(raw.stages.length,0)
  assert.equal(raw.check,'')
})

test('a live block takes precedence, approval is authoritative and closed goals have no next step', () => {
  const blocked = {...goal,flow,checkpoint:'tomorrow',notice:{kind:'blocked',taskId:'sub',text:'paper missing',who:'Buyer'}}
  assert.equal(progressPath(blocked).issue.text,'paper missing')
  assert.equal(progressPath(blocked).issue.who,'Buyer')
  const done = progressPath({...blocked,status:'done',doneAt:6*day})
  assert.equal(done.stages.length,0)
  assert.equal(done.check,'')
  assert.equal(done.issue,undefined)
  assert.equal(done.excerpt,goal.progress)
})

test('a fork follows visible parents only, with reviewers and rework at the correct depth', () => {
  const child = (id, parentTaskId, relation='subtask') => ({...goal,id,parentTaskId,relation})
  const sources = [
    child('invisible','hidden'), child('unrelated',undefined), child('same',undefined), child('audit','owner','reviewOf'),
    child('fix','audit','reworkOf'), child('handoff','owner','delegate'),
    {...goal, relation:'primary'}, {...child('plain',undefined), dependsOn:['owner']}
  ]
  const tree = taskBranches({...goal,sources})
  assert.deepEqual(tree.root.children.map(n=>n.source.id),['audit','handoff'])
  assert.equal(tree.root.children[0].children[0].source.id,'fix')
  assert.equal(taskBranches({...goal,sources},'hidden').root.source.id, goal.id)
  assert.equal(taskBranches({...goal,sources},'invisible').root.source.id, goal.id)
  assert.equal(taskBranches({...goal,sources},'audit').parent.id, goal.id)
})

test('large forks page in bounded groups and deep chains stay explorable', () => {
  const sources = Array.from({length:1000}, (_,i)=>({...goal, id:'c'+i, parentTaskId:goal.id, relation:'delegate'}))
  const page = taskBranches({...goal,sources}, goal.id, 1)
  assert.equal(page.pages,250)
  assert.deepEqual(page.root.children.map(n=>n.source.id),['c4','c5','c6','c7'])
  const chain = sources.map((s,i)=>({...s, parentTaskId:i ? sources[i-1].id : goal.id}))
  const deep = taskBranches({...goal,sources:chain},'c700')
  assert.equal(deep.root.children[0].children[0].source.id,'c702')
  assert.ok(deep.root.children[0].children[0].more)
  assert.equal(deep.root.children[0].children[0].children.length,0)
})

test('a delivered subtask does not claim the goal has been delivered', () => {
  const marked = { ...goal, notice:{kind:'delivered',taskId:'part'} }
  assert.equal(progressPath(marked).delivery,false)
  assert.equal(progressPath({...goal,notice:{kind:'delivered',taskId:goal.id}}).delivery,true)
})

test('a tagged issue keeps the subject and does not require a second tag in flow', () => {
  const report = {...goal,progress:'[At risk] Printer: no paper left; resupply tomorrow'}
  assert.match(progressPath(report).issue.text,/Printer: no paper left/)
  assert.match(progressPath({...report,flow:{current:'Proof'}}).issue.text,/no paper left/)
  assert.equal(progressPath({...goal,progress:'[Blocked] test: no access'}).issue.kind,'blocked')
})

test('newer execution replaces stale stages and a superseded check stays in details', () => {
  const execution = {at:7*day,who:'B',taskId:'sub',kind:'progress',text:'#71 Retry underway, ETA 18:30'}
  const milestone = {at:6*day,who:'C',taskId:'sub',kind:'resumed',text:'Timeout'}
  const g = {...goal,flow,execution,milestone,checkpoint:'old ETA 15:24',checkpointAt:5*day}
  const path = progressPath(g)
  assert.deepEqual(path.stages.map(s=>s.update?.kind),['resumed','progress'])
  assert.match(path.stages[1].body,/18:30/)
  const measured = progressPath({...g,execution:{...execution,text:'Run j_1234567890abcdef estimated completion 18:30, fallback 20:00。Internal details.'}})
  assert.match(measured.stages[1].body,/18:30/)
  assert.doesNotMatch(measured.stages[1].body,/j_|Internal/)
  assert.ok(!JSON.stringify(path).includes('15:24'))
  assert.equal(path.staleCheck,true)
  assert.equal(path.issue,undefined)
  assert.equal(progressPath({...g,checkpointAt:8*day,checkpoint:'new check'}).check,'new check')
  const fresh = progressPath({...g,progressAt:9*day})
  assert.equal(fresh.stages[1].body,flow.current)
  assert.equal(progressPath({...g,progressAt:9*day,checkpointOutdated:true}).check,'')
  const risk=progressPath({...g,execution:{...execution,text:'[At risk] disk full'}})
  assert.equal(risk.issue.text,'disk full')
  assert.equal(risk.issue.who,'B')
  const blocked = progressPath({...g,notice:{kind:'blocked',text:'paper missing',taskId:'another'}})
  assert.equal(blocked.issue.text,'paper missing')
  const done = progressPath({...g,status:'done'})
  assert.equal(done.stages.length,0)
})

test('hold is explicit and never inferred from prose, late updates stay out of the plan', () => {
  const g={...goal,flow,progress:'pause?',checkpoint:'next week',checkAt:8*day,notice:{kind:'blocked',text:'old reason'}}
  assert.equal(progressPath(g).stages.length,3)
  for (const tracking of ['paused','taken_over']) {
    const path=progressPath({...g,tracking})
    assert.equal(path.stages.length,0)
    assert.equal(path.issue,undefined)
    assert.equal(path.excerpt,'')
    assert.equal(path.check,'')
  }
})
