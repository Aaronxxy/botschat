import { t, locale } from '@/lib/t'
import { cn } from '@/lib/utils'
import { fileUrl } from '@/lib/api'
import type { SwarmEvent, SwarmFile, SwarmJob, SwarmJump, SwarmState, SwarmStep, SwarmViewData } from '@/lib/swarm'
import { ChevronRight, Download, FileCheck2, Timer } from 'lucide-react'

export const card = 'min-w-0 rounded-card border border-border bg-card'
export const input = 'w-full min-w-0 max-w-full text-ellipsis rounded-control border border-border bg-card px-2.5 py-2 text-[14px] text-foreground outline-none focus:border-brand focus:ring-1 focus:ring-brand disabled:opacity-60'
export const button = 'inline-flex min-h-8 shrink-0 items-center justify-center gap-1.5 rounded-control border border-border bg-card px-2.5 py-1.5 text-[13px] font-medium hover:bg-accent disabled:cursor-not-allowed disabled:opacity-50'
export const primary = 'inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 rounded-control bg-foreground px-3 py-1.5 text-[13px] font-medium text-background hover:opacity-90 disabled:opacity-50'
export const sub = 'text-xs leading-5 text-muted-foreground'

export function timestamp(at?: number) {
  if (!at) return '–'
  return new Date(at).toLocaleString(locale(), { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })
}
export function clock(at?: number) {
  if (!at) return '–'
  return new Date(at).toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit', hour12: false })
}
export function names(data: SwarmViewData) {
  const map = new Map(data.members.map(m => [m.id, m.name]))
  map.set(data.run.owner, t('我'))
  return (id?: string) => id ? map.get(id) || id : t('系统')
}
export function stateLabel(state: SwarmState) {
  return ({ running: t('运行中'), paused: t('已暂停'), completed: t('已结束'), cancelled: t('已取消') })[state] || state
}
export function stepLabel(v: SwarmStep) {
  if (v.state === 'ready_review' && v.reason?.startsWith('approval')) return v.reason === 'approval_pending' || v.reason === 'approval' ? t('待批准') : t('未获批准')
  return ({
    done: t('已完成'), waiting: t('等待中'), queued: t('待接单'), doing: t('执行中'),
    blocked: t('受阻'), stale: t('待重验'), skipped: t('已跳过'), frozen: t('已冻结'),
    cancelled: t('已取消'), ready_review: t('等待审核人'), review: t('待独审'),
    ready_rework: t('等待返工'),
  })[v.state] || v.state
}
export function reason(k?: string) {
  const labels: Record<string, string> = {
    approval: t('正在申请批准'), approval_pending: t('等待 owner 明确批准'),
    approval_declined: t('已拒绝'), approval_missing: t('尚未发起审批'),
    approval_comment: t('仅有文字回复'), approval_canceled: t('审批已取消'),
    prior_job: t('等待原作业退出'), stage: t('等待前一阶段结束'), inputs: t('等待输入'), parallel: t('已达并行上限'),
    host: t('同机名额已满'), worker: t('成员在处理其他步骤'),
    authority: t('请核对成员与授权'), direction: t('等待确认新指令'),
    wake_from: t('唤醒策略限制'), agent_budget: t('成员唤醒额度不足'),
    budget: t('额度不足'), org: t('组织限制'), stale: t('版本已失效'),
    paused: t('已暂停'), pressure:t('主机负载较高，暂缓派工'), ancestor:t('等待上级并行名额'), peer:t('协作提醒已失效'), quota:t('调用额度待处理'),
    turns:t('已达本轮上限'), unavailable:t('模型不可用'),
  }
  return k ? labels[k] || k : ''
}
export function eventLabel(kind: string) {
  const labels: Record<string, string> = {
    branch_completed:t('子协作完成'), branch_cancelled:t('子协作取消'), branch:t('拆分子协作'), return:t('子协作回传'), parent_pause:t('上级暂停'), parent_resume:t('上级恢复'), parent_cancel:t('上级取消'),
    peer:t('定向提醒'), stall:t('停滞提醒'), quiet:t('已提醒主管'), narrate:t('请求更新摘要'), summary:t('进度摘要'),
    model:t('调整成员模型'), quota:t('调用额度待处理'), restored:t('恢复派工'), recover:t('保存并恢复调用'),
    channel_create:t('创建频道'), channel_subscribe:t('加入频道'), channel_unsubscribe:t('移出频道'), channel_archive:t('归档频道'),
    helper_queued:t('临时执行者排队'), helper_started:t('临时执行者启动'), helper_done:t('临时结果返回'), helper_failed:t('临时执行失败'),
    helper_stopping:t('临时执行者等待退出'), helper_cancelled:t('临时分工取消'), helper_unknown:t('临时执行者失联'), helpers:t('临时分工汇总'),
    start: t('启动协作'), adopt: t('接管已有任务'), assign: t('派工'), check: t('定时检查'), accepted: t('已接单'),
    progress: t('进度自报'), post: t('留言'), delivery: t('提交交付'), review: t('请求独审'),
    reject: t('审核退回'), done: t('验收完成'), complete: t('请求汇总'),
    rework: t('返工'), blocked: t('受阻'), invalidated: t('结果失效'), attention: t('通知主管'),
    authority: t('授权变化'), unfrozen: t('已解除冻结'), continue: t('恢复执行'),
    pause: t('暂停'), resume: t('恢复'), cancel: t('取消协作'), limits: t('调整并行上限'),
    skip: t('跳过分支'), skipped: t('已跳过'), cancelled: t('已取消'), retry: t('重新派工'),
    reassign: t('改派'), job_queued: t('作业排队'), job_started: t('作业启动'), job_done: t('作业完成'),
    job_skipped: t('作业未启动'), job_lost: t('作业失联'), job_failed: t('作业失败'),
  }
  return labels[kind] || kind
}
export function dispatchLabel(e: SwarmEvent) {
  if (!e.dispatch) return ''
  switch (e.dispatch) {
    case 'pending': return e.reason ? reason(e.reason) + ' · ' + t('下次检查') + ' ' + timestamp(e.due) : t('已排队，预计 {time} 投递', { time: timestamp(e.due) })
    case 'held': return t('未唤醒') + ' · ' + reason(e.reason)
    case 'sent': return t('已投递')
    case 'closed': return t('历史通知')
    case 'cancelled': return t('已撤销')
  }
}
export function Status({ step, label }: { step: SwarmStep; label?: string }) {
  return <span className={cn('inline-flex max-w-full items-center gap-1.5 text-xs font-medium',
    step.state === 'done' ? 'text-emerald-700 dark:text-emerald-400'
      : ['stale', 'blocked', 'frozen'].includes(step.state) ? 'text-amber-700 dark:text-amber-400'
      : ['doing', 'review', 'queued'].includes(step.state) ? 'text-sky-700 dark:text-sky-400' : 'text-muted-foreground')}>
    <span className="size-1.5 shrink-0 rounded-full bg-current" />{label || stepLabel(step)}
  </span>
}
export function Files({ files, data, jump }: { files: SwarmFile[]; data: SwarmViewData; jump: SwarmJump }) {
  const name = names(data)
  return files.map(f => (
    <details key={f.id} className="group/file min-w-0 rounded-control border bg-background px-3 py-2">
      <summary className="flex cursor-pointer list-none items-center gap-2">
        <FileCheck2 className="size-4 shrink-0 text-muted-foreground" />
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{f.name}</span>
        <span className={sub}>v{f.version} · #{f.seq}</span>
        <ChevronRight className="size-3.5 shrink-0 group-open/file:rotate-90" />
      </summary>
      <div className="mt-2 flex flex-col gap-1.5 text-xs">
        <div className="break-all font-mono text-muted-foreground">{f.size.toLocaleString(locale())} B · SHA-256 {f.sha256}</div>
        {!f.receipts.length && <p>{t('暂无接收回执')}</p>}
        {f.receipts.map(rc => <div className="flex flex-wrap items-center gap-x-3 gap-y-1" key={rc.id}>
          <strong className="[overflow-wrap:anywhere]">{name(rc.id)}</strong>
          {rc.downloadedAt ? <span>{t('已下载')} {timestamp(rc.downloadedAt)}</span> : null}
          {rc.verifiedAt ? <span>{t('已校验')} {timestamp(rc.verifiedAt)}</span> : null}
          {rc.usedAt ? <span className="text-emerald-700 dark:text-emerald-400">{t('已使用')} {timestamp(rc.usedAt)}</span> : null}
        </div>)}
        <div className="flex flex-wrap gap-3">
          <button className="py-1 text-brand hover:underline" onClick={() => jump(data.run.groupId, f.seq)}>{t('交付原文')} #{f.seq}</button>
          <a className="flex items-center gap-1 py-1 text-brand hover:underline" href={fileUrl(f.id)} download={f.name}><Download className="size-3.5" />{t('下载原件')}</a>
        </div>
      </div>
    </details>
  ))
}
export function Jobs({ jobs }: { jobs: SwarmJob[] }) {
  return jobs.map(j => <div key={j.id} className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs">
    <Timer className="size-3.5 shrink-0" />
    <span className="font-medium">{eventLabel('job_' + (j.state === 'running' ? 'started' : j.state))}</span>
    <span className="min-w-0 [overflow-wrap:anywhere]">{j.label}</span>
    <span className="min-w-0 text-muted-foreground [overflow-wrap:anywhere]">{j.id} · {timestamp(j.endedAt || j.startedAt)} {j.exitCode != null && t('退出码 {code}', { code: j.exitCode })}</span>
  </div>)
}
