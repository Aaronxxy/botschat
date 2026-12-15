import { useEffect, useRef, useState } from 'react'
import { ArrowUpRight, ChevronDown, Download, FileText, Files, RefreshCw, Search, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api, errorText } from '@/lib/api'
import { fmtDateTime, fmtSize } from '@/lib/format'
import { receipt, uploadOriginal, validateFiles, verifiedDownload, type FilePage, type ProjectFile } from '@/lib/project-files'
import { useStore } from '@/lib/store'
import { t } from '@/lib/t'
import type { Task } from '@/lib/tasks'

type Props = { task?: Task; jump?: (gid: string, seq: number) => void; onEvidence?: (seq: number) => void }

export function ProjectFiles({ task, jump, onEvidence }: Props) {
  const groups = useStore(s => s.groups)
  const me = useStore(s => s.me?.id)
  const [gid, setGid] = useState(task?.groupId ?? '')
  const [search, setSearch] = useState('')
  const [version, setVersion] = useState('')
  const [page, setPage] = useState<FilePage>()
  const [refresh, setRefresh] = useState(0)
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState('')
  const [percent, setPercent] = useState(0)
  const [selected, setSelected] = useState<File[]>([])
  const [opKey, setKey] = useState('')
  const input = useRef<HTMLInputElement>(null)
  const transfer = useRef<AbortController | null>(null)
  const query = new URLSearchParams({ groupId: gid, taskId: task?.id ?? '', q: search, version }).toString()
  const group = groups.find(g => g.id === gid)
  const canSend = !!group && !task?.freezeReason && task?.status !== 'done' && !__PICHAT_DEMO__
  const name = (id: string) => groups.find(g => g.id === id)?.name || id
  const [cursor, setCursor] = useState('')
  const reload = () => { setCursor(''); setRefresh(n => n + 1) }
  const reset = () => { setSelected([]); setNotice(''); setErr(''); setCursor('') }
  useEffect(() => () => transfer.current?.abort(), [])
  useEffect(() => {
    const ac = new AbortController()
    if (!cursor) setPage(undefined)
    setLoading(true)
    const timer = window.setTimeout(() => {
      api<FilePage>('GET', '/project-files?' + query + '&before=' + encodeURIComponent(cursor), undefined, { signal: ac.signal })
        .then(data => {
          if (!ac.signal.aborted) setPage(prev => ({
            files: [...(cursor ? prev?.files ?? [] : []), ...(data.files ?? [])],
            next: data.next || '',
          }))
        })
        .catch(e => { if (!ac.signal.aborted) setErr(errorText(e)) })
        .finally(() => { if (!ac.signal.aborted) setLoading(false) })
    }, search ? 200 : 0)
    return () => { window.clearTimeout(timer); ac.abort() }
  }, [query, cursor, refresh, search])

  async function run(id: string, fn: (signal: AbortSignal) => Promise<string>) {
    if (transfer.current) return
    const ac = new AbortController()
    transfer.current = ac
    setBusy(id); setPercent(0); setErr(''); setNotice('')
    try {
      const text = await fn(ac.signal)
      if (!ac.signal.aborted) { setNotice(text); reload() }
    } catch (e) {
      if (!ac.signal.aborted) setErr(errorText(e))
    } finally {
      transfer.current = null
      setBusy('')
    }
  }
  const send = () => run('upload', async signal => {
    validateFiles(selected)
    const ids: string[] = []
    for (const f of selected) {
      ids.push(await uploadOriginal(f, gid, signal, n => setPercent(Math.floor((ids.length * 100 + n) / selected.length))))
    }
    const { message } = await api<{ message: { seq: number; files: unknown[] } }>('POST', '/groups/' + encodeURIComponent(gid) + '/messages',
      { text: t('分享项目文件'), files: ids, fileTaskId: task?.id, opKey }, { signal })
    if (!message.seq || message.files?.length !== ids.length) throw Error(t('请核对原消息后再重试'))
    setSelected([]); setSearch(''); setVersion('')
    return t('已发送到群聊消息 #{n}', { n: message.seq })
  })
  const download = (f: ProjectFile) => run(f.id, async signal => {
    const data = await verifiedDownload(f, signal, setPercent)
    signal.throwIfAborted()
    const url = URL.createObjectURL(data)
    const a = document.createElement('a')
    a.href = url
    a.download = f.name
    a.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 60000)
    return t('SHA-256 校验通过，已交给浏览器保存')
  })
  return (
    <div className="grid min-w-0 gap-3 text-[13px]">
      {!task && (
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-full min-w-0 sm:w-auto sm:flex-1">
            <Search className="absolute top-2 left-2.5 size-4 text-muted-foreground" />
            <Input type="search" className="bg-card pl-8" placeholder={t('搜索文件名、任务或提交人')} aria-label={t('搜索项目文件')} value={search} onChange={e => { setSearch(e.target.value); setCursor(''); setErr('') }} />
          </div>
          <select aria-label={t('文件所在群')} value={gid} disabled={!!busy} onChange={e => { reset(); setGid(e.target.value) }}
            className="h-8 min-w-0 flex-1 rounded-lg border bg-card px-2 sm:max-w-44">
            <option value="">{t('所有可见群')}</option>
            {groups.map(g => <option key={g.id} value={g.id}>{g.name}</option>)}
          </select>
          <Input className="w-20 bg-card" type="number" min="1" placeholder={t('版本号')} aria-label={t('版本号')} value={version} onChange={e => { setVersion(e.target.value.replace(/\D/g, '')); setCursor(''); setErr('') }} />
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <span className="min-w-0 flex-1 text-xs text-muted-foreground">{task ? t('附件会立即发到本群。关联交付需另行保存。') : group ? t('同一群、同一任务下的同名文件按版本保留。') : t('选择一个群即可发送原件。')}</span>
        <Button type="button" size="icon-sm" variant="ghost" aria-label={t('刷新文件')} disabled={loading || !!busy} onClick={() => { setErr(''); reload() }}><RefreshCw className={loading ? 'animate-spin' : ''} /></Button>
        {canSend && <>
          <input hidden type="file" multiple ref={input} onChange={e => {
            const list = Array.from(e.currentTarget.files ?? [])
            e.currentTarget.value = ''
            setNotice(''); setErr('')
            try {
              validateFiles(list)
              setSelected(list)
              setKey('project-' + Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-'))
            } catch (err) { setSelected([]); setErr(errorText(err)) }
          }} />
          <Button type="button" variant="outline" size="sm" disabled={!!busy} onClick={() => input.current?.click()}><Upload />{t('选择原件')}</Button>
        </>}
      </div>
      {!!selected.length && canSend && <div className="grid min-w-0 gap-2 rounded-lg border bg-muted/30 p-3">
        {selected.map(f => <div className="truncate" key={f.name}>{f.name} · {fmtSize(f.size)}</div>)}
        <div className="text-xs break-all text-muted-foreground">{t('发送至 {group} · 单个文件上限 256 MB', { group: name(gid) })}</div>
        <div className="flex justify-end gap-2">
          <Button type="button" size="sm" variant="ghost" disabled={!!busy} onClick={() => setSelected([])}>{t('取消')}</Button>
          <Button type="button" size="sm" disabled={!!busy} onClick={send}>{t('发送到群聊')}</Button>
        </div>
      </div>}
      {busy && <div className="flex items-center gap-2">
        <progress className="h-1.5 min-w-0 flex-1 accent-foreground" max={100} value={percent} />{percent}%
        <Button type="button" size="xs" variant="outline" onClick={() => transfer.current?.abort()}>{t('停止传输')}</Button>
      </div>}
      {err && <p role="alert" className="break-words text-destructive">{err}</p>}
      {notice && <p role="status" className="text-xs text-brand">{notice}</p>}
      {page && !page.files.length && !err && <div className="grid justify-items-center gap-2 py-4 text-muted-foreground"><Files className="size-5" />{t('暂无匹配文件')}</div>}
      {page?.files.map(f => {
        const mine = f.receipts.find(r => r.id === me)
        return (
          <article key={f.id} className="grid min-w-0 gap-2 rounded-card border bg-card p-3">
            <div className="flex min-w-0 items-start gap-2">
              <FileText className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
              <div className="min-w-0 flex-1">
                <div className="flex min-w-0 items-center gap-2">
                  <h3 className="truncate font-medium" title={f.name}>{f.name}</h3>
                  <span className="shrink-0 rounded bg-accent px-1.5 text-xs tabular-nums">V{f.version}</span>
                </div>
                <p className="mt-0.5 text-xs break-words text-muted-foreground">{fmtSize(f.size)} · {f.uploaderName} · {fmtDateTime(f.createdAt)}</p>
              </div>
              <Button type="button" size="icon-sm" variant="outline" title={t('校验并下载原件')} aria-label={t('下载 {file}', { file: f.name })} disabled={!!busy} onClick={() => download(f)}><Download /></Button>
            </div>
            {!task && <div className="flex min-w-0 items-center justify-between gap-2 text-xs">
              <span className="truncate text-body">{name(f.groupId)}{f.taskTitle && ' · ' + f.taskTitle}</span>
              <Button type="button" variant="link" size="xs" onClick={() => jump?.(f.groupId, f.seq)}>#{f.seq}<ArrowUpRight /></Button>
            </div>}
            <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-2 text-xs">
              <details className="min-w-0 basis-full">
                <summary className="flex cursor-pointer items-center gap-1 text-muted-foreground">
                  <ChevronDown className="size-3" />{t('校验与回执')} · {t('{n} 人已校验', { n: f.receipts.filter(r => r.verifiedAt).length })} · {t('{n} 人已使用', { n: f.receipts.filter(r => r.usedAt).length })}
                </summary>
                <p className="mt-2 font-mono break-all select-all">{f.id}</p>
                <p className="my-1 font-mono break-all text-muted-foreground select-all">SHA-256 {f.sha256}</p>
                {f.series !== f.name && <p className="break-all">{t('文件系列')} · {f.series}</p>}
                {f.receipts.map(r => <p key={r.id} className="mt-1 break-words">
                  {r.name} · {t('已下载')} {fmtDateTime(r.downloadedAt)}
                  {r.verifiedAt && ' · ' + t('已校验') + ' ' + fmtDateTime(r.verifiedAt)}
                  {r.usedAt && ' · ' + t('已使用') + ' ' + fmtDateTime(r.usedAt)}
                </p>)}
              </details>
              {task && <span className="text-muted-foreground">#{f.seq}</span>}
              {!!mine?.verifiedAt && !mine.usedAt && <Button type="button" size="xs" variant="outline" disabled={!!busy} onClick={() => run('use', async signal => {
                await receipt(f, 'used', signal)
                return t('已记录实际使用')
              })}>{t('确认已使用')}</Button>}
              {task && onEvidence && task.deliverySeq !== f.seq && <Button type="button" size="xs" variant="outline" onClick={() => onEvidence(f.seq)}>{t('填入交付编号')}</Button>}
            </div>
          </article>
        )
      })}
      {page?.next && <Button type="button" variant="outline" disabled={loading || !!busy} onClick={() => setCursor(page.next)}>{t('查看更多文件')}</Button>}
    </div>
  )
}
