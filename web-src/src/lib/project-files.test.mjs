import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { digestBlob, uploadOriginal, validateFiles, verifiedDownload } from './project-files.ts'

const block = 4 * 1024 * 1024
const sum = bytes => createHash('sha256').update(bytes).digest('hex')
const id = 'f_abcdefghijklmnop'
const gid = 'g_example'
const data = Buffer.alloc(block + 135, 97)
const file = new File([data], '配对.csv')
const signal = new AbortController().signal
const meta = { id, groupId: gid, sha256: sum(data), size: data.length }

function mockNetwork(t, fetch) {
  globalThis.__PICHAT_DEMO__ = false
  t.after(() => { delete globalThis.__PICHAT_DEMO__ })
  t.mock.method(globalThis, 'fetch', fetch)
}

test('project file validation, chunk hashing and cancellation', async () => {
  validateFiles([file])
  assert.throws(() => validateFiles([file, file]))
  assert.throws(() => validateFiles([new File([], 'empty')]))
  assert.throws(() => validateFiles([{ name: 'large', size: 256 * 1024 * 1024 + 1 }]))
  assert.throws(() => validateFiles(Array.from({ length: 9 }, (_, n) => ({ name: String(n), size: 1 }))))
  assert.equal(await digestBlob(file, signal), meta.sha256)
  await assert.rejects(digestBlob(file, AbortSignal.abort()), { name: 'AbortError' })
})

test('project upload resumes at the saved offset and checks every digest', async t => {
  const uploadId = 'up_abcdefghijklmnop'
  let offset = 35
  const progress = []
  mockNetwork(t, async (url, init) => {
    if (init.method === 'POST') {
      assert.equal(url, '/api/v1/groups/g_example/file-uploads')
      assert.equal(JSON.parse(init.body).sha256, meta.sha256)
      return Response.json({ offset, uploadId, chunkBytes: block, fileId: offset === data.length ? id : '', sha256: 'incorrect' })
    }
    assert.equal(url, '/api/v1/file-uploads/' + uploadId + '?offset=' + offset)
    assert.equal(init.headers['X-Pichat-Chunk'], sum(data.subarray(offset, offset + block)))
    offset += init.body.size
    return Response.json({ offset, sha256: meta.sha256, fileId: offset === data.length ? id : '' })
  })
  assert.equal(await uploadOriginal(file, gid, signal, n => progress.push(n)), id)
  assert.deepEqual(progress, [99, 100])
  await assert.rejects(uploadOriginal(file, gid, signal, () => {}))
})

test('verified download retries a disconnected range and withholds verification on mismatch', async t => {
  const events = [], ranges = []
  mockNetwork(t, async (url, init) => {
    if (url.endsWith('/receipts')) {
      events.push(JSON.parse(init.body).state)
      return Response.json({})
    }
    const range = init.headers.Range.slice(6)
    ranges.push(range)
    if (ranges.length === 2) throw new TypeError('disconnected')
    const [start, end] = range.split('-').map(Number)
    return new Response(data.subarray(start, end + 1), {
      status: 206, headers: { 'content-range': 'bytes ' + range + '/' + data.length },
    })
  })
  const blob = await verifiedDownload(meta, signal, () => {})
  assert.deepEqual(Buffer.from(await blob.arrayBuffer()), data)
  assert.deepEqual(ranges, ['0-4194303', '4194304-4194438', '4194304-4194438'])
  assert.deepEqual(events, ['downloaded', 'verified'])
  await assert.rejects(verifiedDownload({ ...meta, sha256: '0'.repeat(64) }, signal, () => {}))
  assert.deepEqual(events, ['downloaded', 'verified', 'downloaded'])
})
