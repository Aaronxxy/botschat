import { useEffect, useRef, type RefObject } from 'react'
import { markRead } from '@/lib/store'
import type { Message } from '@/lib/types'

// We have one server cursor. Remember visible rows beyond a gap, but never
// advance over the gap (a jump, a background tab, or an unloaded page).
export function useVisibleRead(
  gid: string,
  meId: string,
  last: number,
  messages: Message[],
  root: RefObject<HTMLElement | null>,
  paused: boolean,
) {
  const seen = useRef(new Set<number>())
  useEffect(() => {
    seen.current = new Set()
  }, [gid, meId])
  useEffect(() => {
    const scroller = root.current
    if (!scroller || paused || !messages.length) return
    const visible = new Set<HTMLElement>()
    let cursor = last
    const visited = seen.current
    for (const seq of visited) if (seq <= cursor) visited.delete(seq)
    for (const m of messages) if (m.seq > cursor && m.author?.id === meId) visited.add(m.seq)
    let timer: ReturnType<typeof setTimeout>
    const check = () => {
      if (
        document.visibilityState !== 'visible' ||
        document.querySelector(
          '[role=dialog][data-state=open],[role=alertdialog][data-state=open],dialog[open]:not(.visual-surface),dialog.visual-surface[data-expanded]',
        )
      )
        return
      const panel = scroller.getBoundingClientRect()
      for (const row of visible) {
        const bounds = row.getBoundingClientRect()
        const top = Math.max(bounds.top, panel.top, 0)
        const bottom = Math.min(bounds.bottom, panel.bottom, innerHeight)
        if (bottom - top < Math.min(18, bounds.height * 0.7)) continue
        if (bounds.height <= 0 || bounds.width <= 0) continue
        const at = document.elementFromPoint((bounds.left + bounds.right) / 2, (top + bottom) / 2)
        if (!at || !row.contains(at)) continue
        const from = Number(row.dataset.seq)
        const end = Number(row.dataset.through) || from
        for (let i = from; i <= end; i++) if (i > cursor) visited.add(i)
      }
      let next = cursor
      while (visited.has(next + 1)) next++
      if (next > cursor) {
        cursor = next
        markRead(gid, cursor)
      }
    }
    const schedule = () => {
      clearTimeout(timer)
      timer = setTimeout(check, 90)
    }
    const observer =
      typeof IntersectionObserver === 'undefined'
        ? null
        : new IntersectionObserver(
            (entries) => {
              for (const e of entries) {
                const el = e.target as HTMLElement
                if (e.isIntersecting) visible.add(el)
                else visible.delete(el)
              }
              schedule()
            },
            { root: scroller },
          )
    for (const row of scroller.querySelectorAll<HTMLElement>('[data-seq]')) {
      if (Number(row.dataset.through ?? row.dataset.seq) > cursor) {
        if (observer) observer.observe(row)
        else visible.add(row)
      }
    }
    const overlays = new MutationObserver(schedule)
    scroller.addEventListener('close', schedule, true)
    overlays.observe(document.body, { childList: true })
    scroller.addEventListener('scroll', schedule, { passive: true })
    document.addEventListener('visibilitychange', schedule)
    window.addEventListener('online', schedule)
    schedule()
    return () => {
      observer?.disconnect()
      overlays.disconnect()
      scroller.removeEventListener('close', schedule, true)
      scroller.removeEventListener('scroll', schedule)
      document.removeEventListener('visibilitychange', schedule)
      window.removeEventListener('online', schedule)
      clearTimeout(timer)
    }
  }, [gid, meId, last, messages, root, paused])
}
