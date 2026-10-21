import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { classifyHomeData, homePlacementCandidates, placeHomeData, readHomeDataRoot } from './lib/home-data.mjs'

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const hookMarker = '# orafo-home-data'

function stagedPaths() {
  const result = spawnSync('git', ['diff', '--cached', '--name-only', '-z'], { cwd: repoRoot, encoding: 'utf8' })
  if (result.status !== 0) throw new Error(result.stderr || '无法读取暂存文件')
  return result.stdout.split('\0').filter(Boolean)
}

function fileSize(rel) {
  const absolute = path.join(repoRoot, rel)
  if (!fs.existsSync(absolute) || !fs.statSync(absolute).isFile()) return 0
  return fs.statSync(absolute).size
}

function check() {
  const blocked = stagedPaths().map(rel => ({ rel, ...classifyHomeData(rel, fileSize(rel)) })).filter(item => item.home)
  if (!blocked.length) {
    console.log('暂存内容可以提交。运行数据、证据、媒体和测试产物没有进入暂存。')
    return
  }
  console.error('这些内容应留在家里电脑，不能提交到 Gitee：')
  for (const item of blocked) console.error(`- ${item.rel}（${item.reason}）`)
  process.exitCode = 1
}

function place(copy) {
  const configured = readHomeDataRoot(repoRoot)
  if (!configured) {
    console.error('还没有家里数据目录。在家里电脑把绝对路径写入 ORAFO_HOME_DATA，或写入 .local/home-data-root 的第一行。')
    process.exitCode = 2
    return
  }
  const entries = homePlacementCandidates(repoRoot)
  const result = placeHomeData(repoRoot, configured, entries, { copy })
  const receipt = { at: new Date().toISOString(), moved: result.moved, skipped: result.skipped }
  fs.appendFileSync(path.join(result.destinationRoot, 'placement-log.jsonl'), JSON.stringify(receipt) + '\n')
  console.log(`家里数据目录：${result.destinationRoot}`)
  for (const item of result.moved) console.log(`已放入 ${item.rel}（${item.mode}）`)
  for (const item of result.skipped) console.log(`未移动 ${item.rel}：${item.reason}`)
  if (!result.moved.length && !result.skipped.length) console.log('没有待放入家里电脑的数据目录。')
}

function installHook() {
  const hookPath = path.join(repoRoot, '.git', 'hooks', 'pre-commit')
  const script = `#!/bin/sh\n${hookMarker}\ncd "$(dirname "$0")/../.." || exit 1\nnode scripts/home-data.mjs check\n`
  if (fs.existsSync(hookPath)) {
    const current = fs.readFileSync(hookPath, 'utf8')
    if (!current.includes(hookMarker)) {
      console.error(`已有其他 pre-commit：${hookPath}。没有覆盖它。请在其中调用 node scripts/home-data.mjs check。`)
      process.exitCode = 2
      return
    }
  }
  fs.mkdirSync(path.dirname(hookPath), { recursive: true })
  fs.writeFileSync(hookPath, script)
  console.log(`已安装提交前检查：${hookPath}`)
}

const command = process.argv[2] || 'check'
if (command === 'check') check()
else if (command === 'place') place(process.argv.includes('--copy'))
else if (command === 'install-hook') installHook()
else {
  console.error('用法：node scripts/home-data.mjs check|place|install-hook')
  process.exitCode = 2
}
