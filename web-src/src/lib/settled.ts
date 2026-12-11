// Fork-local: a counter that only moves once it has stopped moving for a while. Task events come
// in bursts (an agent creates, starts and writes progress within seconds); refetching a page on
// each of them costs a slow round trip apiece, so pages refetch once the burst has settled.
import { useEffect, useState } from 'react'

/** How long a burst of task events may pause before the page refetches. */
export const SETTLE_MS = 1500

/** `value`, but a change shows only after it has stayed the same for `ms`. The first value is at once. */
export function useSettled<T>(value: T, ms = SETTLE_MS): T {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    if (Object.is(value, settled)) return
    const id = setTimeout(() => setSettled(value), ms)
    return () => clearTimeout(id)
  }, [value, settled, ms])
  return settled
}
