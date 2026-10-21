import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'
import { assertOutsideRepository, classifyHomeData, placeHomeData, readHomeDataRoot } from './lib/home-data.mjs'

test('runtime data and media stay home while source stays in git', () => {
  for (const rel of ['evidence/run/a.mp4', 'backend/.data/media/a.bin', 'e2e/test-results-canvas/a.png', '.env.local', 'ComfyUI/README.md', 'docs/design/studio/__pycache__/a.pyc']) {
    assert.equal(classifyHomeData(rel).home, true, rel)
  }
  for (const rel of ['README.md', 'backend/internal/harness/http.go', 'docs/design/2026-10-需求台账.md', 'web/public/fonts/OFL-NotoSansSC.txt']) {
    assert.equal(classifyHomeData(rel).home, false, rel)
  }
  assert.equal(classifyHomeData('backend/openapi.json', 12 * 1024 * 1024).home, false)
  assert.equal(classifyHomeData('docs/design/large-dump.json', 21 * 1024 * 1024).home, true)
})

test('home directory must be an absolute path outside the repository', () => {
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-repo-'))
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-home-'))
  assert.throws(() => assertOutsideRepository(repo, path.join(repo, 'evidence')), /仓库外面/)
  assert.equal(assertOutsideRepository(repo, home), path.resolve(home))
  fs.writeFileSync(path.join(repo, 'root.txt'), 'D:\\orafo-data\n# comment\n')
  assert.equal(readHomeDataRoot(repo, {}, { existsSync: file => file.endsWith('home-data-root'), readFileSync: () => '  \n# skip\nD:\\orafo-data\n' }), 'D:\\orafo-data')
  assert.equal(readHomeDataRoot(repo, { ORAFO_HOME_DATA: ' E:\\data ' }, { existsSync: () => false, readFileSync: () => '' }), 'E:\\data')
})

test('place moves a fixture directory and does not replace an existing home copy', () => {
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-repo-'))
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-home-'))
  fs.mkdirSync(path.join(repo, 'evidence'), { recursive: true })
  fs.writeFileSync(path.join(repo, 'evidence', 'note.txt'), 'keep')
  const first = placeHomeData(repo, home, ['evidence'])
  assert.equal(first.moved.length, 1)
  assert.equal(fs.readFileSync(path.join(home, 'orafo', 'evidence', 'note.txt'), 'utf8'), 'keep')
  assert.equal(fs.existsSync(path.join(repo, 'evidence')), false)
  fs.mkdirSync(path.join(repo, 'evidence'), { recursive: true })
  fs.writeFileSync(path.join(repo, 'evidence', 'other.txt'), 'new')
  const second = placeHomeData(repo, home, ['evidence'])
  assert.equal(second.moved.length, 0)
  assert.equal(second.skipped[0].reason, '家里目录里已经有同名内容')
  assert.equal(fs.existsSync(path.join(repo, 'evidence', 'other.txt')), true)
})
