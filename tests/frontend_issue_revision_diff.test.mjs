import assert from 'node:assert/strict'
import test from 'node:test'
import { loadFrontend } from './frontendLoader.mjs'

test('message revision diff marks insertions and deletions and preserves the exact text', async () => {
  const { issueRevisionDiff } = await loadFrontend("export { issueRevisionDiff } from './src/components/issues/issueRevisionDiff'")
  assert.deepEqual(issueRevisionDiff('test', 'test 2'), [
    { kind: 'unchanged', text: 'test' },
    { kind: 'added', text: ' 2' },
  ])
  const before = 'Old café\n<example> 🧩'
  const after = 'New café\n<test> 🎞️'
  const parts = issueRevisionDiff(before, after)
  assert.equal(parts.filter(part => part.kind !== 'added').map(part => part.text).join(''), before)
  assert.equal(parts.filter(part => part.kind !== 'removed').map(part => part.text).join(''), after)
  assert.ok(parts.some(part => part.kind === 'removed' && part.text.includes('Old')))
  assert.ok(parts.some(part => part.kind === 'added' && part.text.includes('New')))
})
