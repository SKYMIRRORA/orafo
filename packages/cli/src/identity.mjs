import { execFileSync } from 'node:child_process';
import { readFileSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { CLI_VERSION } from './version.mjs';

const here = dirname(fileURLToPath(import.meta.url));

export function displayString({ release, commit, dirty, tagged }) {
  const short = /^[0-9a-f]{12}$/.test(commit ?? '') ? commit : '';
  if (dirty === true) return short ? `${release}-dev+${short}.dirty` : `${release}-dev.dirty`;
  if (dirty === false && tagged && short) return release;
  if (dirty === false && short) return `${release}-dev+${short}`;
  return `${release}-dev`;
}

function findRoot(start) {
  let dir = start;
  for (let hop = 0; hop < 8; hop += 1) {
    try {
      const text = readFileSync(join(dir, 'VERSION'), 'utf8').trim();
      if (text === CLI_VERSION) {
        statSync(join(dir, '.git'));
        return dir;
      }
    } catch { /* keep walking */ }
    const parent = dirname(dir);
    if (parent === dir) break;
    dir = parent;
  }
  return '';
}

function git(root, args) {
  return execFileSync('git', ['-C', root, ...args], {
    timeout: 30000,
    windowsHide: true,
    encoding: 'utf8',
    env: { ...process.env, GIT_TERMINAL_PROMPT: '0', GCM_INTERACTIVE: 'Never' },
  }).trim();
}

export function observeFrom(start) {
  const release = CLI_VERSION;
  const blank = { release, commit: '', dirty: null, tagged: false, display: displayString({ release, commit: '', dirty: null, tagged: false }) };
  const root = findRoot(start);
  if (!root) return { ...blank, inRepo: false };
  let commit = '';
  try {
    const full = git(root, ['rev-parse', 'HEAD']);
    commit = /^[0-9a-f]{40}$/.test(full) ? full.slice(0, 12) : '';
  } catch {
    return { ...blank, inRepo: true };
  }
  let dirty = null;
  try {
    dirty = git(root, ['status', '--porcelain']).length > 0;
  } catch {
    return { release, commit, dirty, tagged: false, inRepo: true, display: displayString({ release, commit, dirty, tagged: false }) };
  }
  let tagged = false;
  try {
    tagged = dirty === false && commit !== '' && git(root, ['tag', '--points-at', 'HEAD']).split(/\r?\n/).includes(`v${release}`);
  } catch {
    tagged = false;
  }
  return { release, commit, dirty, tagged, inRepo: true, display: displayString({ release, commit, dirty, tagged }) };
}

let observed;
export function observeWorkspace() {
  observed ??= observeFrom(here);
  return observed;
}
