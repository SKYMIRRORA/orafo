import test from 'node:test'
import assert from 'node:assert/strict'
import { isHomeOnlyReference } from './lib/feature-reference-policy.mjs'

test('runtime directories are recorded without requiring local copies', () => {
  for (const name of ['evidence/run/receipt.json', '.local/report.json', 'backend/.data/a.png', 'e2e/test-results-a/report.json']) {
    assert.equal(isHomeOnlyReference(name), true, name)
  }
})

test('source, research media and path escapes still require validation', () => {
  for (const name of ['docs/design/missing.md', 'docs/design/refs/a.png', 'docs/design/contracts/a.json', 'docs/example.mp4', '../evidence/a.json', 'evidence-other/a.json']) {
    assert.equal(isHomeOnlyReference(name), false, name)
  }
})
