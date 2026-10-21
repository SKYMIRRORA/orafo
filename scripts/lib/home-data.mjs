import fs from 'node:fs'
import path from 'node:path'

export const LARGE_FILE_BYTES = 20 * 1024 * 1024

const PREFIXES = [
  'evidence/',
  'backend/.data/',
  'backend/.bin/',
  '.local/',
  'deploy/sandbox/.runtime/',
  'e2e/playwright-report/',
  'node_modules/',
  'ComfyUI/',
  'new-api/',
  'claude-code/',
  'deepseek-harness/',
]

const EXTENSIONS = new Set([
  '.mp4', '.mov', '.mkv', '.webm', '.avi',
  '.wav', '.mp3', '.flac', '.aac',
  '.zip', '.7z', '.rar', '.iso',
  '.db', '.sqlite', '.sqlite3',
  '.exe', '.dll', '.bin',
  '.psd', '.blend',
])

const LARGE_FILE_ALLOW = new Set(['backend/openapi.json'])

const PLACE_DIRECTORIES = [
  'evidence',
  'backend/.data',
  'backend/.bin',
  'deploy/sandbox/.runtime',
  '.local',
]

export function normalizeRel(value) {
  return String(value).replace(/\\/g, '/').replace(/^\.\//, '').replace(/^\/+/, '')
}

export function classifyHomeData(relPath, size = 0) {
  const rel = normalizeRel(relPath)
  if (!rel || rel === '.' || rel.split('/').includes('..')) return { home: true, reason: '非法路径' }
  if (rel === '.env' || rel.startsWith('.env.')) return { home: true, reason: '本机环境文件' }
  if (PREFIXES.some(prefix => rel === prefix.slice(0, -1) || rel.startsWith(prefix))) return { home: true, reason: '家里数据目录' }
  if (rel.startsWith('e2e/test-results')) return { home: true, reason: '测试产物' }
  if (rel.split('/').includes('__pycache__') || rel.endsWith('.pyc')) return { home: true, reason: '本机缓存' }
  const extension = path.posix.extname(rel).toLowerCase()
  if (EXTENSIONS.has(extension)) return { home: true, reason: '媒体或打包数据' }
  if (size >= LARGE_FILE_BYTES && !LARGE_FILE_ALLOW.has(rel)) return { home: true, reason: '超过 20MiB 的新文件' }
  return { home: false, reason: '可随源码提交' }
}

export function assertOutsideRepository(repoRoot, homeRoot) {
  if (!homeRoot || !path.isAbsolute(homeRoot)) throw new Error('家里数据目录必须是绝对路径')
  const repo = path.resolve(repoRoot)
  const home = path.resolve(homeRoot)
  const relative = path.relative(repo, home)
  if (relative === '' || (!relative.startsWith('..') && !path.isAbsolute(relative))) throw new Error('家里数据目录必须在 Git 仓库外面')
  return home
}

export function readHomeDataRoot(repoRoot, env = process.env, fileSystem = fs) {
  const fromEnv = env.ORAFO_HOME_DATA?.trim()
  if (fromEnv) return fromEnv
  const file = path.join(repoRoot, '.local', 'home-data-root')
  if (!fileSystem.existsSync(file)) return ''
  const line = fileSystem.readFileSync(file, 'utf8').split(/\r?\n/).map(item => item.trim()).find(item => item && !item.startsWith('#'))
  return line || ''
}

export function homePlacementCandidates(repoRoot, fileSystem = fs) {
  const found = PLACE_DIRECTORIES.filter(rel => fileSystem.existsSync(path.join(repoRoot, rel)))
  const e2e = path.join(repoRoot, 'e2e')
  if (fileSystem.existsSync(e2e)) {
    for (const name of fileSystem.readdirSync(e2e)) {
      if (name === 'test-results' || name.startsWith('test-results-')) found.push(path.posix.join('e2e', name))
    }
  }
  return found
}

export function placeHomeData(repoRoot, homeRoot, entries, options = {}) {
  const destinationRoot = assertOutsideRepository(repoRoot, homeRoot)
  const fileSystem = options.fileSystem || fs
  const copyAcrossDevices = options.copy === true
  const moved = []
  const skipped = []
  fileSystem.mkdirSync(destinationRoot, { recursive: true })
  for (const rel of entries) {
    const source = path.join(repoRoot, rel)
    const destination = path.join(destinationRoot, 'orafo', rel)
    if (!fileSystem.existsSync(source)) {
      skipped.push({ rel, reason: '源目录不存在' })
      continue
    }
    if (fileSystem.existsSync(destination)) {
      skipped.push({ rel, reason: '家里目录里已经有同名内容' })
      continue
    }
    fileSystem.mkdirSync(path.dirname(destination), { recursive: true })
    try {
      fileSystem.renameSync(source, destination)
      moved.push({ rel, mode: 'rename' })
    } catch (error) {
      if (error?.code !== 'EXDEV' || !copyAcrossDevices) {
        skipped.push({ rel, reason: error?.code === 'EXDEV' ? '跨磁盘需要显式 --copy' : error.message })
        continue
      }
      fileSystem.cpSync(source, destination, { recursive: true })
      fileSystem.rmSync(source, { recursive: true, force: true })
      moved.push({ rel, mode: 'copy' })
    }
  }
  return { destinationRoot, moved, skipped }
}
