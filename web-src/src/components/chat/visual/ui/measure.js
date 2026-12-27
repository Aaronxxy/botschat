import { useLayoutEffect, useState } from 'preact/hooks'

// Keep measuring when an initially empty chart gains its first observations.
export function useWidth() {
  const [node, ref] = useState(null)
  const [width, set] = useState(300)
  useLayoutEffect(() => {
    if (!node) return
    const measure = () => {
      if (node.clientWidth) set(node.clientWidth)
    }
    measure()
    // A width change can also change a chart's height. Defer re-rendering
    // out of the observer delivery cycle, especially on a rotating phone.
    let frame
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(measure)
    })
    observer.observe(node)
    return () => { observer.disconnect(); cancelAnimationFrame(frame) }
  }, [node])
  return [ref, width]
}
