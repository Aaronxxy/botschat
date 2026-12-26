import type { GoalUpdate } from '@/lib/goal-lines'
import { t } from '@/lib/t'

export function trackingLabel(tracking?: string) {
  return tracking === 'taken_over' ? t('人工接管') : tracking === 'paused' ? t('已暂停跟进') : t('恢复跟进')
}

export function updateLabel(kind: GoalUpdate['kind']) {
  const labels = {
    passed: t('分工验收通过'), completed: t('分工已完成'), delivered: t('分工已交付'),
    resumed: t('受阻后已恢复'), blocked: t('关联任务受阻'), rejected: t('审核未通过'),
    frozen: t('关联任务已冻结'), unfrozen: t('解除冻结'), withdrawn: t('撤回交付'),
    started: t('分工进行中'), pending: t('分工待办'), progress: t('执行进展'),
  }
  return labels[kind]
}
