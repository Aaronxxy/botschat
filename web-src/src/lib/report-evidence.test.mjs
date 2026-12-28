import test from 'node:test'
import assert from 'node:assert/strict'
import { reportEvidence } from './report-evidence.ts'

test('only an explicit last appendix can be folded, leaving the whole summary visible', () => {
  for (const [title, nl] of [['核查依据', '\n'], ['Technical evidence', '\r\n']]) {
    const summary = '未完成。还有 2 个风险。' + nl + '需你选择时间。'
    const evidence = '#12 · Keep the original 10:30 UTC timestamp.' + nl + '| 1 | 2 |'
    assert.deepEqual(reportEvidence(summary + nl + nl + '## ' + title + nl + evidence), { summary, title, evidence })
  }
  for (const text of ['Plain old report', 'text\n## Technical evidence\nbody', 'text\n\n## 核查依据\n',
    'text\n\n## 核查依据\nfile\n## 待决定\nask', '~~~md\n\n## 核查依据\ntext\n~~~'])
    assert.equal(reportEvidence(text), null)
})
