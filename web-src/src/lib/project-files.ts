import { sha256 } from '@noble/hashes/sha2.js'
import { bytesToHex } from '@noble/hashes/utils.js'
import { api, jsonHeaders, parseBody } from './api.ts'
import { t } from './t.ts'

export type FileReceipt = { id: string; name: string; downloadedAt: number; verifiedAt: number | null; usedAt: number | null }
export type ProjectFile = {
  id: string
  name: string
  series: string
  version: number
  size: number
  sha256: string
  groupId: string
  groupName: string
  taskId: string
  taskTitle: string
  uploaderName: string
  uploaderId: string
  createdAt: number
  seq: number
  receipts: FileReceipt[]
}
export type FilePage = { files: ProjectFile[]; next: string }
type Upload = { uploadId: string; chunkBytes: number; offset: number; sha256?: string; fileId?: string }
type Progress = (percent: number) => void
const block = 4 * 1024 * 1024
export const MAX_ORIGINAL_SIZE = 256 * 1024 * 1024

export async function digestBlob(blob: Blob, signal: AbortSignal) {
  const hash = sha256.create()
  for (let i = 0; i < blob.size; i += block) {
    signal.throwIfAborted()
    hash.update(new Uint8Array(await blob.slice(i, i + block).arrayBuffer()))
  }
  return bytesToHex(hash.digest())
}

export function validateFiles(files: File[]) {
  if (files.length < 1 || files.length > 8) throw Error(t('每次可发送 1 到 8 份文件'))
  if (new Set(files.map(f => f.name)).size !== files.length) throw Error(t('请分开发送同名文件'))
  if (files.some(f => !f.size || f.size > MAX_ORIGINAL_SIZE)) throw Error(t('文件不能为空，单个原件最大 256 MB'))
}

// Re-selecting the same bytes after a disconnect resumes at the server offset.
export async function uploadOriginal(file: File, gid: string, signal: AbortSignal, progress: Progress) {
  const sum = await digestBlob(file, signal)
  let session = await api<Upload>('POST', '/groups/' + encodeURIComponent(gid) + '/file-uploads',
    { name: file.name, size: file.size, sha256: sum }, { signal })
  const { uploadId, chunkBytes } = session
  if (!/^up_[a-z2-7]{16}$/.test(uploadId) || !Number.isSafeInteger(chunkBytes) || chunkBytes < 1 || chunkBytes > block) throw Error(t('无效的上传会话'))
  while (!session.fileId) {
    const start = session.offset
    if (!Number.isSafeInteger(start) || start < 0 || start > file.size) throw Error(t('无效的上传会话'))
    const piece = file.slice(start, start + chunkBytes)
    const path = '/file-uploads/' + uploadId + '?offset=' + start
    const response = await fetch('/api/v1' + path, {
      method: 'PUT', signal, redirect: 'error', body: piece,
      headers: { ...jsonHeaders(), 'Content-Type': 'application/octet-stream', 'X-Pichat-Chunk': await digestBlob(piece, signal) },
    })
    session = parseBody<Upload>(response, path, await response.text())
    if (session.offset !== start + piece.size || (!piece.size && !session.fileId)) throw Error(t('无效的上传会话'))
    progress(Math.floor(session.offset * 100 / file.size))
  }
  if (!/^f_[a-z2-7]{16}$/.test(session.fileId) || session.offset !== file.size || session.sha256 !== sum) throw Error(t('原件校验失败，请重新传输'))
  return session.fileId
}

function resource(f: ProjectFile) {
  return '/groups/' + encodeURIComponent(f.groupId) + '/files/' + encodeURIComponent(f.id)
}

export function receipt(file: ProjectFile, state: 'downloaded' | 'verified' | 'used', signal: AbortSignal) {
  return api('POST', resource(file) + '/receipts', { state, sha256: file.sha256 }, { signal })
}

export async function verifiedDownload(file: ProjectFile, signal: AbortSignal, progress: Progress) {
  if (!(file.size > 0 && file.size <= MAX_ORIGINAL_SIZE)) throw Error(t('文件不能为空，单个原件最大 256 MB'))
  const hash = sha256.create()
  const parts: ArrayBuffer[] = []
  const path = resource(file) + '/content'
  for (let i = 0; i < file.size; i += block) {
    const end = Math.min(file.size, i + block) - 1
    const range = i + '-' + end
    for (let attempt = 0; ; attempt++) {
      try {
        const r = await fetch('/api/v1' + path, { signal, redirect: 'error', headers: { Range: 'bytes=' + range } })
        if (!r.ok) parseBody(r, path, await r.text())
        if (r.status !== 206 || r.headers.get('content-range') !== 'bytes ' + range + '/' + file.size) throw Error(t('原件校验失败，请重新传输'))
        const data = await r.arrayBuffer()
        if (data.byteLength !== end - i + 1) throw Error(t('原件校验失败，请重新传输'))
        hash.update(new Uint8Array(data))
        parts.push(data)
        break
      } catch (e) {
        if (signal.aborted || attempt >= 2 || !(e instanceof TypeError)) throw e
      }
    }
    progress(Math.floor(100 * (end + 1) / file.size))
  }
  await receipt(file, 'downloaded', signal)
  if (bytesToHex(hash.digest()) !== file.sha256) throw Error(t('原件校验失败，请重新传输'))
  await receipt(file, 'verified', signal)
  return new Blob(parts, { type: 'application/octet-stream' })
}
