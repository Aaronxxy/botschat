import { useDecisionStatus } from '@/components/chat/use-decision-status'
import { useEffect, useMemo } from 'react'
import { ClipboardCheck } from 'lucide-react'
import { DecisionCard } from '@/components/chat/decision-card'
import { Empty, Page } from '@/components/pichat/page'
import { loadDecisions, setState, useStore } from '@/lib/store'
import type { Decision } from '@/lib/types'
import { t } from '@/lib/t'

/** #/decisions: open decisions agents asked of me, across all groups (v0.4.0). */
export function Decisions() {
  const list = useStore((s) => s.decisions)
  const { status, stale } = useDecisionStatus()
  useEffect(() => {
    loadDecisions()
  }, [])
  const byGroup = useMemo(() => {
    const m = new Map<string, Decision[]>()
    for (const d of list ?? []) m.set(d.groupId, [...(m.get(d.groupId) ?? []), d])
    return [...m.values()]
  }, [list])

  return (
    <Page title={t('待决定')} back="#/">
      {stale ? (
        <p role="status" className="mb-3 text-[13px] text-muted-foreground">
          {list?.length ? t('暂时无法核对，以下是上次的待决定记录。') : t('暂时无法核对待决定事项，正在重新连接。')}
          <button className="ml-2 text-brand" onClick={() => loadDecisions()}>{t('重试')}</button>
        </p>
      ) : status === 'loading' && <p role="status">{t('加载中')}</p>}
      {!list?.length && (stale || status === 'loading') ? null : !list?.length ? (
        <Empty icon={<ClipboardCheck />} title={t('没有等你决定的事')}>
          {t('Agent 的提问会显示在这里，答复会发回原对话。')}
        </Empty>
      ) : (
        <div className="flex flex-col gap-6">
          {byGroup.map((ds) => (
            <section key={ds[0].groupId} className="flex flex-col gap-2.5">
              <h2 className="text-[13px] font-medium text-muted-foreground">{ds[0].groupName || t('私聊')}</h2>
              {ds.map((d) => (
                <DecisionCard key={d.id} d={d} canAnswer source={
                  <a
                    href={`#/g/${d.groupId}?seq=${d.seq}`}
                    onClick={() => setState({ focus: { gid: d.groupId, seq: d.seq } })}
                    className="ml-auto text-brand hover:underline"
                  >
                    {t('查看对话 #{seq}', { seq: d.seq })}
                  </a>
                } />
              ))}
            </section>
          ))}
        </div>
      )}
    </Page>
  )
}
