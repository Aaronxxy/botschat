import { useEffect } from 'react'
import { loadDecisions, useStore } from '@/lib/store'

// Both the inbox and the task filter must recover from an inconclusive
// request. Subscribe once per active page, never once per decision card.
export function useDecisionStatus() {
  const status = useStore((s) => s.decisionsState)
  const stale = useStore((s) => s.disconnected) || status === 'unknown'
  useEffect(() => {
    if (!stale) return
    const refresh = () => {
      if (!document.hidden) void loadDecisions()
    }
    const timer = window.setInterval(refresh, 15000)
    window.addEventListener('online', refresh)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      clearInterval(timer)
      window.removeEventListener('online', refresh)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [stale])
  return { status, stale }
}
