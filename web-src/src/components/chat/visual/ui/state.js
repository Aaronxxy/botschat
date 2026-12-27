import { useState, useEffect } from 'preact/hooks'

// Persist deliberately named local parameters only. Ordinary useState is
// transient. Each view owns a separate, bounded state slot in this tab.
export function useSavedState(key, initial) {
  const [value, setValue] = useState(() => {
    const saved = window.openai.widgetState?.privateContent
    return saved && Object.hasOwn(saved, key) ? saved[key] : typeof initial === 'function' ? initial() : initial
  })
  useEffect(() => {
    const state = window.openai.widgetState
    window.openai.setWidgetState({
      ...state, privateContent: { ...state?.privateContent, [key]: value },
    }).catch(() => {}) // Local interaction should survive a full or unavailable store.
  }, [key, value])
  return [value, setValue]
}
