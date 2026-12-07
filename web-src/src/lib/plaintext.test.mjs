import { test } from 'node:test'
import assert from 'node:assert/strict'
import { plainText } from './plain-text.ts'
test('plain text keeps underscores inside words', () => {
  assert.equal(plainText('围栏表 dim_rt_trip_fence_hf 的分区'), '围栏表 dim_rt_trip_fence_hf 的分区')
  assert.equal(plainText('`dim_rt_trip_region_biz_hf` 表'), 'dim_rt_trip_region_biz_hf 表')
  assert.equal(plainText('这是 _强调_ 和 __加粗__'), '这是 强调 和 加粗')
  assert.equal(plainText('**重点** 和 *斜体* 和 ~~删掉~~'), '重点 和 斜体 和 删掉')
  assert.equal(plainText('snake_case_name'), 'snake_case_name')
})
