import test from 'node:test'
import assert from 'node:assert/strict'
import { handoffStage, dependants, inputFiles, isInteraction, mentionEdges, mergeHistory, requestLead, memberStep, stepCounts, stepLayers, stepOwner } from './swarm.ts'

const step = (key, needs=[], stage=1) => ({key, worker:key, taskId:'t_'+key, state:'waiting', needs, stage})
const steps=[step('A'), step('B',['A']), step('C',['A']), step('D',['A']), step('E'), step('F'), step('G',['D'],2)]

test('Swarm: gates do not fabricate data dependencies or progress', () => {
  const plan = steps.map(s => ({...s, state: ['A','E','F'].includes(s.key) ? 'doing' : 'waiting'}))
  assert.deepEqual(stepLayers(plan).map(x=>x.map(v=>v.key)),[['A','E','F'],['B','C','D'],['G']])
  assert.deepEqual(dependants(plan,'A').map(s=>s.key), ['B','C','D','G'])
  assert.deepEqual(dependants(plan,'E'), [])
  assert.deepEqual(stepCounts(plan),{done:0,doing:3,review:0,queued:0,waiting:4,blocked:0,skipped:0})
  assert.equal(stepOwner({...plan[0],state:'review',reviewer:'F'}),'F')
  assert.equal(stepOwner({...plan[0],reviewer:'F'}),'A')
  assert.equal(memberStep({...plan[0],reviewer:'F'},'F').state,'waiting')
  assert.equal(memberStep({...plan[0],state:'review',reviewer:'F'},'F').state,'review')
  assert.equal(memberStep({...plan[0],state:'done',reviewer:'F'},'F').state,'done')
  assert.equal(stepCounts([{state:'stale'},{state:'frozen'},{state:'doing',reminders:2}]).blocked,3)
})

test('Swarm: a receipt must match the accepted input and file, including version and batch',()=>{
  const original = {...steps[0], state:'done', outputs:['tier_a_core.npz'], scopeVersion:2,deliverySeq:127}
  const file = {taskId:'t_A',seq:127,name:'tier_a_core.npz'}
  const data = {run:{steps:[original]}, files:[file,{...file,seq:125},{...file,taskId:'t_B'},{...file,name:'wrong.txt'}]}
  const stepB = {...steps[1],inputs:[{taskId:'t_A',scopeVersion:2,deliverySeq:127}]}
  assert.deepEqual(inputFiles(data,stepB),[file])
  original.state='stale'
  assert.deepEqual(inputFiles(data,stepB),[])
  original.state='done'
  original.scopeVersion++
  assert.deepEqual(inputFiles(data,stepB),[])
})

test('Swarm: only delivered notices and explicit posts make edges. Broadcast counts never multiply',()=>{
  const ids=['lead','A','B','C','F']
  const assigned = {kind:'assign',from:'lead',to:'A',dispatch:'sent',seq:143}
  const log = [{...assigned,dispatch:'held'},{...assigned,dispatch:'cancelled'},assigned,
    {...assigned,dispatch:'closed',seq:144},{kind:'post',from:'F',text:'@all @A'}, {kind:'post',from:'A',to:'F'},
    {kind:'skipped',from:'lead',to:'C'}, {kind:'progress',from:'A',text:'@lead 18/63'}]
  assert.equal(log.filter(isInteraction).length,4)
  const compact=mentionEdges(log,ids,false)
  assert.deepEqual(compact.links.map(e=>[e.from,e.to,e.count]),[['lead','A',2],['A','F',1]])
  const expanded=mentionEdges(log,ids,true)
  assert.equal(expanded.broadcasts,1)
  assert.equal(expanded.links.filter(e=>e.broadcast).length,4)
  assert.ok(!expanded.active.has('B'))
  assert.equal(mentionEdges(log.slice(0,2),ids,true).links.length,0)
})

test('Swarm: replay paging deduplicates IDs and uses current dispatch state',()=>{
  assert.deepEqual(mergeHistory([{id:4,dispatch:'pending'},{id:1}],[{id:4,dispatch:'sent'},{id:5}]), [{id:1},{id:4,dispatch:'sent'},{id:5}])
})

test('Swarm: select one authorised coordinator or leave the choice open',()=>{
  const owners = [{id:'a1',nick:'Lina'},{id:'a2',nick:'Sana'}]
  assert.equal(requestLead(owners,'research'),'*')
  assert.equal(requestLead(owners,'@Sana compare'),'a2')
  assert.equal(requestLead(owners,'compare','a1'),'a1')
  assert.equal(requestLead(owners,'@Lina @Sana compare'),'*')
  assert.equal(requestLead([owners[1]],'compare'),'a2')
})

test('Swarm replay counts a peer handoff once and keeps private posts out of @all',()=>{
  const events=[
    {id:1,kind:'post',from:'A',channel:'inputs'},
    {id:2,kind:'post',from:'A',channel:'inputs',to:'B'},
    {id:3,kind:'peer',from:'A',channel:'inputs',to:'B',dispatch:'sent',seq:9,ref:2},
  ]
  const {broadcasts,links}=mentionEdges(events,['A','B','C'],true)
  assert.equal(broadcasts,0)
  assert.equal(links.length,1)
  assert.equal(links[0].count,1)
  assert.equal(links[0].to,'B')
  assert.equal(stepCounts([{state:'doing',reason:'quota'}]).blocked,1)
})

test('handoff badges use only current cards, notices and real child links', () => {
  const step = { key: 'p', taskId:'t_1', worker:'lead', state:'queued', team:true }
  const notice = { step:'p', taskId:'t_1', kind:'assign', to:'lead', dispatch:'pending' }
  assert.equal(handoffStage(step, [notice]), 'pending')
  assert.equal(handoffStage(step, [notice, { ...notice, dispatch:'held' }]), 'held')
  assert.equal(handoffStage(step, [{ ...notice, taskId:'t_old' }]), 'supervisor')
  const doing = { ...step, state:'doing', progress:'已派工' }
  assert.equal(handoffStage(doing, []), 'split')
  assert.equal(handoffStage({ ...doing, child:'sw_sub' }, []), 'delegated')
  for (const [state, phase] of [['running','delegated'], ['paused','paused'], ['completed','returned'], ['cancelled','reassign']]) {
    assert.equal(handoffStage(doing, [], { step:'p', state }), phase)
  }
  assert.equal(handoffStage({ ...doing, team:false }, []), '')
  assert.equal(handoffStage({ ...doing, state:'done' }, []), '')
})
