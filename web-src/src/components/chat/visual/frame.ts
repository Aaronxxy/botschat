import { tabStore } from '@/lib/storage'
import { t } from '@/lib/t'
import { MAX_VISUAL_BYTES, validSnapshot } from '@/lib/visuals'
import type { FileRef } from '@/lib/types'
import { visualDocument } from './document'

export type Draft = { prompt: string; title: string }
interface Events {
  jsx: boolean
  ready: () => void
  height: (px: number) => void
  warning: () => void
  error: (message: string) => void
  offer: (draft: Draft) => void
  escape: () => void
}

// Use only the authenticated download route and metadata from this message.
// Reading a view is a preview, never a receipt for file use or task approval.
export async function readAttachment(groupId: string, file: Pick<FileRef, 'id' | 'size'>, signal: AbortSignal) {
  const response = await fetch('/api/v1/groups/' + encodeURIComponent(groupId) + '/files/' + file.id + '/content', {
    signal, credentials: 'same-origin', redirect: 'error', cache: 'no-store',
  })
  if (!response.ok || !response.body || Number(response.headers.get('content-length')) > MAX_VISUAL_BYTES) {
    await response.body?.cancel()
    throw new Error('Unavailable')
  }
  const reader = response.body.getReader()
  const bytes = new Uint8Array(file.size)
  let offset = 0
  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    if (offset + value.length > file.size) {
      await reader.cancel()
      throw new Error('Size mismatch')
    }
    bytes.set(value, offset)
    offset += value.length
  }
  if (offset !== file.size) throw new Error('Incomplete')
  return new TextDecoder('utf-8', { fatal: true }).decode(bytes)
}

/** Run one visual in a dedicated sandbox. The outer page owns the UI and
 * never installs a window message listener. The nested frame can neither
 * select a file nor address an arbitrary action or storage key. */
export function mountFrame(frame: HTMLIFrameElement, html: string, key: string, events: Events) {
  const bridge = new MessageChannel()
  let channel: MessagePort | undefined
  let stopped = false
  const timer = window.setTimeout(() => events.error(t('交互视图加载超时')), 15000)
  const receive = ({ data }: MessageEvent) => {
    if (stopped || !data || typeof data !== 'object') return
    switch (data.type) {
      case 'ready':
        clearTimeout(timer)
        events.ready()
        break
      case 'size':
        if (Number.isFinite(data.height)) events.height(Math.min(2400, Math.max(44, Math.ceil(data.height))))
        break
      case 'state':
        if (validSnapshot(data.value)) tabStore.setItem(key, data.value)
        break
      case 'draft':
        if (typeof data.prompt === 'string' && data.prompt.trim() && data.prompt.length <= 4000 &&
            typeof data.title === 'string' && data.title.length <= 250)
          events.offer({ prompt: data.prompt, title: data.title })
        break
      case 'escape': events.escape(); break
      case 'warning': events.warning(); break
      case 'error':
        clearTimeout(timer)
        events.error(data.kind === 'blocked' ? t('交互视图包含被禁止的外部资源或操作')
          : data.kind === 'blank' ? t('交互视图没有可显示的内容') : t('交互脚本运行出错') +
            (typeof data.message === 'string' && data.message ? ' · ' + data.message.slice(0, 250) : ''))
        break
    }
  }
  bridge.port1.onmessage = (e) => {
    if (stopped || channel || e.data !== 'visual-ready' || e.ports.length !== 1) return
    channel = e.ports[0]
    channel.onmessage = receive
    bridge.port1.close()
  }
  visualDocument(html, tabStore.getItem(key), events.jsx).then(doc => {
    if (stopped) return
    frame.onload = () => {
      if (stopped) return
      frame.onload = null
      // Opaque sandbox origins cannot be named. Only this frame receives
      // the one-shot port. The message contains no credentials or chat data.
      frame.contentWindow?.postMessage(doc, '*', [bridge.port2])
    }
    frame.src = import.meta.env.BASE_URL + 'visualize.html'
  }).catch(() => { if (!stopped) events.error(t('无法加载交互视图')) })
  return () => {
    stopped = true
    frame.onload = null
    clearTimeout(timer)
    bridge.port1.close()
    bridge.port2.close()
    channel?.close()
  }
}
