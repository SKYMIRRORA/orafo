// Reproduce:
//   node e2e/page-completion-final.build.mjs
//   ORAFO_MEDIA_REVIEW_FFMPEG=<installed ffmpeg executable> node node_modules/@playwright/test/cli.js test -c e2e/page-completion-final.config.ts
//   node e2e/page-completion-final.build.mjs --report
// The default stage6 verifies the current 126-case integration. Older stage
// names are retained for their corresponding historical source checkouts.
// --serve only verifies and serves the already frozen package. It never builds.
// --refresh-tests accepts e2e-only edits after checking every compiled input
// and every package output file still exactly matches the original receipt.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { access, mkdir, readFile, readdir, realpath, lstat, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const stage = process.env.ORAFO_PAGE_COMPLETION_STAGE ?? 'stage6';
if (!['final', 'stage2', 'stage3', 'stage4', 'stage5', 'stage6'].includes(stage)) throw new Error('ORAFO_PAGE_COMPLETION_STAGE must be final or stage2 through stage6.');
const relativeOutput = `.local/page-completion-final${stage === 'final' ? '' : '-' + stage}`;
const relativeDist = `${relativeOutput}/dist`;
const output = path.resolve(root, relativeOutput);
const dist = path.join(output, 'dist');
const receiptFile = path.join(output, 'build-receipt.json');
const mode = process.argv[2] ?? '--build';
if (!['--build', '--verify', '--serve', '--report', '--refresh-tests'].includes(mode)) throw new Error('Use --build, --verify, --serve, --report or --refresh-tests.');
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const orderedHash = rows => sha(JSON.stringify(rows));
const slash = value => value.split(path.sep).join('/');
const git = (...args) => execFileSync('git', args, { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 32 * 1024 * 1024 });

async function fingerprint(paths, base) {
  const rows = [];
  for (const file of [...new Set(paths.map(slash))].sort()) {
    const bytes = await readFile(path.resolve(base, file));
    rows.push({ path: slash(file), bytes: bytes.length, sha256: sha(bytes) });
  }
  return { sha256: orderedHash(rows), files: rows };
}
async function inputs() {
  const external = ['docs/help', 'packages/cli/src', 'scripts/lib', 'backend/internal/harness/script_setter_catalog.json'];
  const candidates = git('ls-files', '--cached', '--others', '--exclude-standard', '-z', '--', 'web', 'e2e', 'package.json', 'package-lock.json', ...external).split('\0').filter(Boolean);
  const paths = candidates.filter(file => !/(^|\/)(node_modules|dist|\.local)(\/|$)/.test(file) && !/(^|\/)\.env(?:\.|$)/.test(file) && (file.startsWith('web/') || external.some(prefix => file === prefix || file.startsWith(prefix + '/')) || file === 'package.json' || file === 'package-lock.json' || /^e2e\/[^/]+\.(?:ts|tsx|mjs|html)$/.test(file)));
  return fingerprint(paths, root);
}
async function outputFiles(directory = dist, prefix = '') {
  const paths = [];
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    if (entry.isSymbolicLink()) throw new Error('Frozen package must not contain symlinks.');
    const relative = path.join(prefix, entry.name);
    if (entry.isDirectory()) paths.push(...await outputFiles(path.join(directory, entry.name), relative));
    else if (entry.isFile()) paths.push(relative);
  }
  return paths;
}
async function artifact() { return fingerprint(await outputFiles(), dist); }
async function verify() {
  const receipt = JSON.parse(await readFile(receiptFile, 'utf8'));
  if (receipt.schemaVersion !== 1 || receipt.dist !== relativeDist) throw new Error('Unrecognized final build receipt.');
  const [source, bundle] = await Promise.all([inputs(), artifact()]);
  if (source.sha256 !== receipt.inputs.sha256) throw new Error('Source/test inputs changed after freezing; explicitly build a new final package before testing.');
  if (bundle.sha256 !== receipt.artifact.sha256) throw new Error('Frozen output bytes changed; refusing to test or report an altered package.');
  return receipt;
}

if (mode === '--build') {
  await mkdir(output, { recursive: true });
  // Vite may recursively empty this one build directory. Resolve it first and
  // reject junctions/symlinks so it cannot touch another checkout or user data.
  const actualOutput = await realpath(output);
  const normalize = value => process.platform === 'win32' ? value.toLowerCase() : value;
  if (normalize(actualOutput) !== normalize(output) || path.dirname(dist) !== output || path.basename(dist) !== 'dist') throw new Error('Final output escaped its explicitly owned build directory.');
  try { const existing = await lstat(dist); if (!existing.isDirectory() || existing.isSymbolicLink() || normalize(await realpath(dist)) !== normalize(dist)) throw new Error('Refusing to empty a redirected final build directory.'); }
  catch (error) { if (error.code !== 'ENOENT') throw error; }
  const before = await inputs();
  const startedAt = new Date().toISOString();
  const vite = path.join(root, 'node_modules/vite/bin/vite.js');
  await access(vite);
  let log = '';
  try {
    log = execFileSync(process.execPath, [vite, 'build', '--outDir', dist, '--emptyOutDir'], { cwd: path.join(root, 'web'), env: { ...process.env, ORAFO_DEV_AUTO_LOGIN: 'false' }, encoding: 'utf8', windowsHide: true, maxBuffer: 32 * 1024 * 1024 });
  } catch (error) {
    await writeFile(path.join(output, 'build.log'), String(error.stdout ?? '') + String(error.stderr ?? ''), 'utf8');
    throw error;
  }
  await writeFile(path.join(output, 'build.log'), log, 'utf8');
  const after = await inputs();
  if (before.sha256 !== after.sha256) throw new Error('Source/test inputs changed during build; final package was not certified.');
  const bundle = await artifact();
  const receipt = { schemaVersion: 1, stage, startedAt, completedAt: new Date().toISOString(), gitHead: git('rev-parse', 'HEAD').trim(), node: process.version, dist: relativeDist, command: 'node e2e/page-completion-final.build.mjs', environment: { ORAFO_PAGE_COMPLETION_STAGE: stage }, inputs: after, artifact: bundle };
  await writeFile(receiptFile, JSON.stringify(receipt, null, 2) + '\n', 'utf8');
  console.log(JSON.stringify({ stage, receipt: `${relativeOutput}/build-receipt.json`, sourceSha256: after.sha256, packageSha256: bundle.sha256, outputFiles: bundle.files.length }));
} else if (mode === '--refresh-tests') {
  const receipt=JSON.parse(await readFile(receiptFile,'utf8'));
  if(receipt.schemaVersion!==1||receipt.dist!==relativeDist)throw new Error('Unrecognized frozen package receipt.');
  const [current,bundle]=await Promise.all([inputs(),artifact()]);
  const compiled=rows=>rows.filter(row=>!row.path.startsWith('e2e/'));
  if(JSON.stringify(compiled(current.files))!==JSON.stringify(compiled(receipt.inputs.files)))throw new Error('A compiled input file changed; tests-only refresh is forbidden. Build a new package explicitly.');
  if(JSON.stringify(bundle.files)!==JSON.stringify(receipt.artifact.files)||bundle.sha256!==receipt.artifact.sha256)throw new Error('An output file changed; tests-only refresh is forbidden.');
  const at=new Date().toISOString(),old=receipt.inputs.sha256;
  receipt.testRefreshes=[...(receipt.testRefreshes??[]),{at,previousInputsSha256:old,inputsSha256:current.sha256,compiledSha256:orderedHash(compiled(current.files)),artifactSha256:bundle.sha256}];
  receipt.inputs=current;await writeFile(receiptFile,JSON.stringify(receipt,null,2)+'\n','utf8');
  console.log(JSON.stringify({refreshedTestsOnly:true,compiledSha256:orderedHash(compiled(current.files)),sourceSha256:current.sha256,packageSha256:bundle.sha256}));
} else {
  const receipt = await verify();
  if (mode === '--serve') {
    process.env.ORAFO_HELP_DIST = dist;
    process.env.ORAFO_HELP_PORT = '5519';
    process.env.ORAFO_DEV_AUTO_LOGIN = 'false';
    process.env.ORAFO_API_TARGET = 'http://127.0.0.1:1';
    await import('./help-center.server.mjs');
  } else if (mode === '--report') {
    const result = JSON.parse(await readFile(path.join(output, 'results.json'), 'utf8'));
    const files = new Map();
    function visit(suite) {
      for (const spec of suite.specs ?? []) for (const test of spec.tests ?? []) {
        const file = slash(path.basename(spec.file ?? suite.file ?? 'unknown'));
        const row = files.get(file) ?? { file, total: 0, passed: 0, failed: 0, skipped: 0 };
        row.total++;
        const status = test.results?.at(-1)?.status;
        if (status === 'passed' && test.expectedStatus === 'passed') row.passed++;
        else if (status === 'skipped' || test.expectedStatus === 'skipped') row.skipped++;
        else row.failed++;
        files.set(file, row);
      }
      for (const child of suite.suites ?? []) visit(child);
    }
    for (const suite of result.suites ?? []) visit(suite);
    const counts = [...files.values()].sort((a, b) => a.file.localeCompare(b.file));
    const integrated = ['stage3', 'stage4', 'stage5', 'stage6'].includes(stage);
    const expectedByFile = { 'account-security.spec.ts': stage === 'stage6' ? 8 : 7, 'billing.spec.ts': 2, 'creation-page-audit.spec.ts': 21, 'director-budget-completion.spec.ts': 20, 'emotion-comparison.spec.ts': 27, 'help-context-navigation.spec.ts': 6, 'model-management.spec.ts': stage === 'stage6' ? 10 : integrated ? 9 : 3, 'page-completion.spec.ts': stage === 'stage5' || stage === 'stage6' ? 6 : 5, 'personal-financial-races.spec.ts': 4, 'personal-tools-races.spec.ts': stage === 'stage6' ? 7 : 6, 'script-setter-recovery.spec.ts': integrated ? 8 : 2, 'workspace-archive-recovery.spec.ts': 1, 'workspace-completion.spec.ts': 6 };
    const expectedTotal = Object.values(expectedByFile).reduce((sum, count) => sum + count, 0);
    const complete = result.stats?.expected === expectedTotal && result.stats?.skipped === 0 && result.stats?.unexpected === 0 && result.stats?.flaky === 0 && counts.length === Object.keys(expectedByFile).length && counts.every(row => row.total === expectedByFile[row.file] && row.passed === row.total && !row.failed && !row.skipped) && !(result.errors ?? []).length;
    const summary = { schemaVersion: 1, stage, complete, packageSha256: receipt.artifact.sha256, sourceSha256: receipt.inputs.sha256, compiledSha256: orderedHash(receipt.inputs.files.filter(row=>!row.path.startsWith('e2e/'))), testSha256: orderedHash(receipt.inputs.files.filter(row=>row.path.startsWith('e2e/'))), gitHeadAtBuild: receipt.gitHead, stats: result.stats, files: counts, boundary: 'Synthetic HTTP receipts and generated media on one frozen production App; not shared deployment, commercial calls or user visual acceptance.' };
    await writeFile(path.join(output, 'final-summary.json'), JSON.stringify(summary, null, 2) + '\n', 'utf8');
    console.log(JSON.stringify(summary, null, 2));
    if (!complete) process.exitCode = 1;
  } else console.log(JSON.stringify({ verified: true, stage, packageSha256: receipt.artifact.sha256, sourceSha256: receipt.inputs.sha256 }));
}
