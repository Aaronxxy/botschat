import { useEffect, useState } from 'react'
import { Section } from '@/components/pichat/page'
import { LANG_OPTIONS, Segmented } from '@/components/pichat/segmented'
import { api } from '@/lib/api'
import { applyLang, fail, notify, setInstanceLang, setState, useStore } from '@/lib/store'
import { t, type Lang } from '@/lib/t'
import type { Me } from '@/lib/types'

const DEFAULT = 'default'

/** Account page: the person's own interface language, or the instance default. */
export function MyLangSection() {
  const me = useStore((s) => s.me)
  const [busy, setBusy] = useState(false)
  if (!me) return null
  const save = async (v: string) => {
    setBusy(true)
    try {
      const r = await api<{ me?: Me }>('PATCH', '/me', { lang: v === DEFAULT ? '' : v })
      setState({ me: r.me ?? { ...me, lang: v === DEFAULT ? '' : v } })
      applyLang()
      notify(t('已保存'))
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Section title={t('界面语言')} description={t('只影响你自己看到的界面。选「跟随实例」就用管理员设的默认语言。')}>
      <div className={busy ? 'pointer-events-none opacity-60' : undefined}>
        <Segmented
          value={me.lang || DEFAULT}
          onValueChange={save}
          options={[{ value: DEFAULT, label: t('跟随实例') }, ...LANG_OPTIONS]}
          label={t('界面语言')}
        />
      </div>
    </Section>
  )
}

/** Admin page: the instance's default language (people who haven't picked one, the login page, group system messages). */
export function InstanceLangSection() {
  const [lang, setLangState] = useState<Lang | null>(null)
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    api<{ lang: Lang }>('GET', '/admin/lang').then((r) => setLangState(r.lang), fail)
  }, [])
  const save = async (v: string) => {
    setBusy(true)
    try {
      const r = await api<{ lang: Lang }>('PUT', '/admin/lang', { lang: v })
      setLangState(r.lang)
      setInstanceLang(r.lang)
      notify(t('已保存'))
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Section
      title={t('默认界面语言')}
      description={t('没有自己选语言的人、登录页、群里的系统消息和 agent 的提示词都用这个语言。每个人可以在「我的账号」里改成自己的。')}
    >
      {lang && (
        <div className={busy ? 'pointer-events-none opacity-60' : undefined}>
          <Segmented value={lang} onValueChange={save} options={LANG_OPTIONS} label={t('默认界面语言')} />
        </div>
      )}
    </Section>
  )
}
