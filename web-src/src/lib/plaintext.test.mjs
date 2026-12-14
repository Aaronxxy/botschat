import { test } from 'node:test'
import assert from 'node:assert/strict'
import { isPlainParagraph, plainText } from './plain-text.ts'

test('only a single plain paragraph can skip Markdown and chat plugins', () => {
  for (const s of ['消息 12 已完成。', 'Meet at 09:30!', '可以吗？😊']) assert.equal(isPlainParagraph(s), true, s)
  for (const s of ['', '    code', '1. item', '- item', '1) item', '***', '**bold**', '_italic_', '~~del~~', 'line\nbreak', '<a>', '&amp;', '`code`', 'www.test.com', 'WWW.test.com', 'http://host', 'a@b.co', '「群名」#12', '@me', '[x](url)', 'a\\*', 'a\0b']) {
    assert.equal(isPlainParagraph(s), false, s)
  }
})
test('identifiers skip parsing only for intraword ASCII underscores', () => {
  for (const s of ['build_id 123', 'a_b_c', 'check v2_0 now']) assert.equal(isPlainParagraph(s), true, s)
  for (const s of ['_a_b_', 'x _bold_ y', 'a__b', 'a_b_', 'a_!_b', 'a_b @user', 'a_b #3', 'a_b &commat;all']) {
    assert.equal(isPlainParagraph(s), false, s)
  }
})

test('plain text keeps underscores inside words', () => {
  assert.equal(plainText('围栏表 dim_rt_trip_fence_hf 的分区'), '围栏表 dim_rt_trip_fence_hf 的分区')
  assert.equal(plainText('`dim_rt_trip_region_biz_hf` 表'), 'dim_rt_trip_region_biz_hf 表')
  assert.equal(plainText('这是 _强调_ 和 __加粗__'), '这是 强调 和 加粗')
  assert.equal(plainText('**重点** 和 *斜体* 和 ~~删掉~~'), '重点 和 斜体 和 删掉')
  assert.equal(plainText('snake_case_name'), 'snake_case_name')
})
