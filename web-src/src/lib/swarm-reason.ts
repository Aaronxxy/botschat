import { t } from './t.ts'

export function reason(k?: string) {
  const labels: Record<string, string> = {
    approval: t('正在申请批准'),
    approval_pending: t('等待 owner 明确批准'),
    approval_declined: t('已拒绝'),
    approval_missing: t('尚未发起审批'),
    approval_comment: t('仅有文字回复'),
    approval_canceled: t('审批已取消'),
    prior_job: t('等待原作业退出'),
    stage: t('等待前一阶段结束'),
    inputs: t('等待输入'),
    parallel: t('已达并行上限'),
    host: t('同机名额已满'),
    worker: t('成员在处理其他步骤'),
    authority: t('请核对成员与授权'),
    direction: t('等待确认新指令'),
    wake_from: t('唤醒策略限制'),
    agent_budget: t('成员唤醒额度不足'),
    budget: t('额度不足'),
    org: t('组织限制'),
    stale: t('版本已失效'),
    paused: t('已暂停'),
    pressure: t('主机负载较高，暂缓派工'),
    ancestor: t('等待上级并行名额'),
    peer: t('协作提醒已失效'),
    quota: t('调用额度待处理'),
    turns: t('已达本轮上限'),
    unavailable: t('模型不可用'),
  }
  return k ? labels[k] || k : ''
}
