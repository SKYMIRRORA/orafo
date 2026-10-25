import { readFile } from 'node:fs/promises';
import { realpathSync } from 'node:fs';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { CLI_VERSION } from '../packages/cli/src/version.mjs';

const exec = promisify(execFile);
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');

export async function auditRelease({ requireClean = false } = {}) {
  const failures = [];
  const version = (await readFile(join(root, 'VERSION'), 'utf8')).trim();
  if (!/^[0-9]+\.[0-9]+\.[0-9]+$/.test(version)) failures.push('VERSION 不是 major.minor.patch');
  if (version !== CLI_VERSION) failures.push(`CLI_VERSION 是 ${CLI_VERSION}，VERSION 是 ${version}`);
  for (const file of ['package.json', 'web/package.json', 'packages/cli/package.json']) {
    const parsed = JSON.parse(await readFile(join(root, file), 'utf8'));
    if (parsed.version !== version) failures.push(`${file} 的 version 是 ${parsed.version}`);
  }
  const go = await readFile(join(root, 'backend/internal/buildinfo/identity.go'), 'utf8');
  if (!go.includes(`const Release = "${version}"`)) failures.push('Go Release 与 VERSION 不一致');
  const changelog = await readFile(join(root, 'CHANGELOG.md'), 'utf8');
  if (!changelog.split(/\r?\n/).includes(`## ${version}`)) failures.push(`CHANGELOG.md 没有 ## ${version}`);
  // A release must carry the same current document projection as CI.
  try {
    await exec(process.execPath, [join(root, 'scripts/feature-progress.mjs'), '--check'], { cwd: root, windowsHide: true, timeout: 60000 });
  } catch { failures.push('功能与进度投影未通过校验，请运行 npm run features:build 和 npm run features:check'); }
  if (requireClean) {
    const status = await exec('git', ['status', '--porcelain'], {
      cwd: root,
      windowsHide: true,
      timeout: 20000,
      env: { ...process.env, GIT_TERMINAL_PROMPT: '0', GCM_INTERACTIVE: 'Never' },
    });
    if (status.stdout.trim()) failures.push('工作区还有未提交差异，不能打标签');
  }
  return failures;
}

const invoked = process.argv[1] ? realpathSync(process.argv[1]) : '';
if (invoked && invoked === realpathSync(fileURLToPath(import.meta.url))) {
  const failures = await auditRelease({ requireClean: true });
  if (failures.length) {
    console.error(failures.join('\n'));
    process.exit(1);
  }
  console.log(JSON.stringify({ release: CLI_VERSION, clean: true }));
}
