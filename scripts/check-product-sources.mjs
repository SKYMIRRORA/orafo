import { execFileSync } from 'node:child_process'
import { lstatSync, readFileSync, realpathSync } from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import postcss from 'postcss'

// This trusted operator script parses changed source in the current isolated
// checkout. Its imports come from the operator script's own installed modules.
// It never imports, evaluates, installs, or executes the source being checked.
const root = realpathSync.native(process.cwd())
const git = (...args) => execFileSync('git', ['-C', root, ...args], {
  encoding: 'utf8', maxBuffer: 4 * 1024 * 1024, timeout: 20_000,
  stdio: ['ignore', 'pipe', 'pipe'],
})
const trackedRoot = realpathSync.native(git('rev-parse', '--show-toplevel').trim())
if (trackedRoot.toLowerCase() !== root.toLowerCase()) throw new Error('source syntax checks must run at the isolated repository root')
const changed = git('diff', '--name-only', '-z', '--no-ext-diff', '--no-textconv', '--diff-filter=ACMRT', 'HEAD', '--').split('\0').filter(Boolean)
const scope = /^(web|packages|scripts|docs)\//
const supported = new Set(['.ts', '.tsx', '.js', '.jsx', '.mjs', '.cjs', '.css', '.json', '.md'])
const files = changed.filter(file => scope.test(file))
let failures = 0
if (!files.length) {
  console.error('FAIL source-syntax: no changed files in the supported source scope')
  process.exitCode = 1
}
for (const file of files) {
  try {
    if (file.includes('\\') || path.isAbsolute(file) || path.posix.normalize(file) !== file || file.split('/').some(part => !part || part === '..' || part.startsWith('.'))) throw new Error('protected or non-relative source path')
    const ext = path.extname(file).toLowerCase()
    if (!supported.has(ext)) throw new Error(`unsupported file type ${ext || '(none)'}`)
    const full = path.resolve(root, ...file.split('/'))
    const relative = path.relative(root, realpathSync(full))
    if (relative.startsWith('..') || path.isAbsolute(relative) || lstatSync(full).isSymbolicLink() || !lstatSync(full).isFile()) throw new Error('source resolved outside a regular local file')
    const raw = readFileSync(full)
    if (raw.length > 256 * 1024) throw new Error('source exceeds the syntax-check size limit')
    const text = new TextDecoder('utf-8', { fatal: true }).decode(raw)
    if (text.includes('\0')) throw new Error('source contains a NUL character')
    if (ext === '.json') JSON.parse(text)
    else if (ext === '.css') postcss.parse(text, { from: file })
    else if (ext !== '.md') {
      const options = { noEmit: true, noLib: true, noResolve: true, allowJs: true, checkJs: false, target: ts.ScriptTarget.Latest, jsx: ts.JsxEmit.Preserve }
      const kind = ext === '.tsx' ? ts.ScriptKind.TSX : ext === '.jsx' ? ts.ScriptKind.JSX : ['.js', '.mjs', '.cjs'].includes(ext) ? ts.ScriptKind.JS : ts.ScriptKind.TS
      const source = ts.createSourceFile(file, text, options.target, true, kind)
      const host = { ...ts.createCompilerHost(options), getSourceFile: name => name === file ? source : undefined, fileExists: name => name === file, readFile: name => name === file ? text : undefined, writeFile() {} }
      const diagnostics = ts.createProgram([file], options, host).getSyntacticDiagnostics(source)
      if (diagnostics.length) {
        const first = diagnostics[0]
        const position = source.getLineAndCharacterOfPosition(first.start ?? 0)
        throw new Error(`line ${position.line + 1}:${position.character + 1} ${ts.flattenDiagnosticMessageText(first.messageText, ' ')}`)
      }
    }
    console.log(`PASS source-syntax ${file} (syntax only)`)
  } catch (error) {
    failures++
    console.error(`FAIL source-syntax ${file}: ${String(error.message ?? error).slice(0, 500)}`)
  }
}
if (failures) process.exitCode = 1
