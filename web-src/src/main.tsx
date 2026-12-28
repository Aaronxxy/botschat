import { StrictMode, useSyncExternalStore } from 'react'
import { createRoot } from 'react-dom/client'
import { LocaleProvider } from '@/lib/i18n'
import { beuiZh } from '@/lib/beui-zh'
import { getLang, subscribeLang } from '@/lib/t'
import App from './App'
import './index.css'

// Changing the language remounts the app (key), so every t() call renders again. beUI
// components default to English and take Chinese from beuiZh.
function Root() {
  const lang = useSyncExternalStore(subscribeLang, getLang)
  return (
    <LocaleProvider key={lang} locale={lang === 'en' ? 'en-US' : 'zh-CN'} messages={lang === 'en' ? undefined : beuiZh}>
      <App />
    </LocaleProvider>
  )
}

document.documentElement.lang = getLang() === 'en' ? 'en' : 'zh-CN'

// botschat: an earlier build of this fork had an opt-in per-device cache (IndexedDB "pichat-cache",
// switch flag "pichat:local-cache"). It was dropped because a message recalled while the browser was
// closed came back from it after a reload. Remove what it left on devices that had it on.
try {
  if (localStorage.getItem('pichat:local-cache') !== null) {
    localStorage.removeItem('pichat:local-cache')
    indexedDB.deleteDatabase('pichat-cache')
  }
} catch {
  /* storage unavailable (private mode) */
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
)
