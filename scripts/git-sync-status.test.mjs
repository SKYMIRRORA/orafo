import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, mkdirSync, realpathSync, rmdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { FETCH_ARGS, inspectRepository, isExpectedOrigin, redactRemoteUrl, syncStatus } from './git-sync-status.mjs';

const script = fileURLToPath(new URL('./git-sync-status.mjs', import.meta.url));
const expected = 'https://github.com/SKYMIRRORA/orafo.git';
const git = (cwd, ...args) => execFileSync('git', args, { cwd: path.resolve(cwd), encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] }).trim();
const commit = (cwd, message) => git(cwd, '-c', 'user.name=Sync Fixture', '-c', 'user.email=sync@example.invalid', '-c', 'core.hooksPath=', 'commit', '-qm', message);

function fixture(t) {
  const root = realpathSync(mkdtempSync(path.join(tmpdir(), 'orafo-git-sync-')));
  t.after(() => {
    const target = realpathSync(root);
    assert.equal(path.dirname(target), realpathSync(tmpdir()));
    assert.ok(path.basename(target).startsWith('orafo-git-sync-'));
    assert.equal(target, root);
    rmSync(target, { recursive: true, force: true });
  });
  const repo = path.join(root, 'repo'), remote = path.join(root, 'remote.git');
  mkdirSync(repo); git(root, 'init', '--bare', '-q', remote); git(repo, 'init', '-q', '-b', 'master');
  git(repo, 'config', '--local', 'core.autocrlf', 'false');
  writeFileSync(path.join(repo, 'tracked.txt'), 'base\n'); git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'base');
  git(repo, 'remote', 'add', 'origin', remote); git(repo, 'push', '-qu', 'origin', 'master'); git(repo, 'remote', 'set-url', 'origin', expected);
  return { root, repo, remote, base: git(repo, 'rev-parse', 'HEAD') };
}

function cli(repo, ...args) {
  return spawnSync(process.execPath, [script, '--json', ...args], { cwd: repo, encoding: 'utf8', windowsHide: true, timeout: 20_000 });
}

test('clean aligned master is read-only, reports absolute cwd and exits zero', t => {
  const { repo, base } = fixture(t), before = git(repo, 'status', '--porcelain');
  const result = cli(repo), report = JSON.parse(result.stdout);
  assert.equal(result.status, 0, result.stderr); assert.equal(realpathSync.native(report.repository), realpathSync.native(repo));
  assert.equal(report.head.commit, base); assert.equal(report.origin.valid, true); assert.equal(report.safeFastForward, false);
  assert.deepEqual(report.head.originMaster, { ref: 'origin/master', ahead: 0, behind: 0 });
  assert.deepEqual(report.fetch, { requested: false, performed: false });
  assert.equal(git(repo, 'status', '--porcelain'), before); assert.equal(git(repo, 'rev-parse', 'HEAD'), base);
});

test('tracked, untracked and staged rename counts do not include file names or contents', t => {
  const { repo } = fixture(t);
  git(repo, 'mv', '--', 'tracked.txt', 'renamed private.txt');
  writeFileSync(path.join(repo, 'secret.txt'), 'private secret content');
  const report = inspectRepository(repo);
  assert.deepEqual(report.workingTree, { tracked: 1, untrackedEntries: 1, conflicted: 0 });
  assert.equal(report.exitCode, 2); assert.equal(report.safeFastForward, false);
  assert.doesNotMatch(JSON.stringify(report), /secret|renamed private/);
});

test('behind clean master is only a safe fast-forward suggestion, task branches never are', t => {
  const { repo, base } = fixture(t);
  writeFileSync(path.join(repo, 'tracked.txt'), 'next\n'); git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'next');
  const newer = git(repo, 'rev-parse', 'HEAD'); git(repo, 'update-ref', 'refs/remotes/origin/master', newer);
  git(repo, 'checkout', '-q', '-b', 'older', base); git(repo, 'branch', '-f', 'master', base); git(repo, 'checkout', '-q', 'master');
  const report = inspectRepository(repo);
  assert.equal(report.exitCode, 2); assert.equal(report.safeFastForward, true); assert.equal(report.head.originMaster.behind, 1);
  git(repo, 'checkout', '-q', '-b', 'codex/task'); git(repo, 'branch', '--set-upstream-to=origin/master', 'codex/task');
  assert.equal(inspectRepository(repo).safeFastForward, false); assert.equal(git(repo, 'rev-parse', 'master'), base);
});

test('tags and local branches cannot shadow the exact GitHub tracking ref', t => {
  const { repo, base } = fixture(t);
  writeFileSync(path.join(repo, 'tracked.txt'), 'shadow-only commit\n');
  git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'shadow-only');
  const shadow = git(repo, 'rev-parse', 'HEAD');
  git(repo, 'tag', 'origin/master', shadow);
  git(repo, 'branch', 'origin/master', shadow);
  git(repo, 'checkout', '-q', '--detach', base);
  git(repo, 'branch', '-f', 'master', base); git(repo, 'checkout', '-q', 'master');
  const report = inspectRepository(repo);
  assert.equal(report.exitCode, 0);
  assert.deepEqual(report.head.originMaster, { ref: 'origin/master', ahead: 0, behind: 0 });
  assert.deepEqual(report.head.upstream, { ref: 'origin/master', ahead: 0, behind: 0 });
  assert.equal(report.safeFastForward, false);
  assert.equal(git(repo, 'rev-parse', 'refs/remotes/origin/master'), base);
  assert.equal(git(repo, 'rev-parse', 'refs/tags/origin/master'), shadow);
  assert.equal(git(repo, 'rev-parse', 'refs/heads/origin/master'), shadow);
});

test('an identically named local upstream is never treated as GitHub master', t => {
  const { repo, base } = fixture(t);
  git(repo, 'branch', 'origin/master', base);
  git(repo, 'branch', '--set-upstream-to=refs/heads/origin/master', 'master');
  writeFileSync(path.join(repo, 'tracked.txt'), 'real remote next\n');
  git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'real remote next');
  const newer = git(repo, 'rev-parse', 'HEAD');
  git(repo, 'update-ref', 'refs/remotes/origin/master', newer);
  git(repo, 'checkout', '-q', '--detach', base);
  git(repo, 'branch', '-f', 'master', base); git(repo, 'checkout', '-q', 'master');
  const report = inspectRepository(repo);
  assert.deepEqual(report.head.upstream, { ref: 'refs/heads/origin/master', ahead: 0, behind: 0 });
  assert.deepEqual(report.head.originMaster, { ref: 'origin/master', ahead: 0, behind: 1 });
  assert.equal(report.safeFastForward, false); assert.equal(report.exitCode, 2);
  assert.match(report.reasons.join('\n'), /上游不在 GitHub origin/);
  assert.match(report.reasons.join('\n'), /master 上游不是 origin\/master/);
});

test('safe-forward advice names the exact remote ref despite a shadow tag', t => {
  const { repo, base } = fixture(t);
  writeFileSync(path.join(repo, 'tracked.txt'), 'real remote next\n');
  git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'real remote next');
  const newer = git(repo, 'rev-parse', 'HEAD');
  git(repo, 'update-ref', 'refs/remotes/origin/master', newer);
  git(repo, 'checkout', '-q', '--detach', base);
  git(repo, 'branch', '-f', 'master', base); git(repo, 'checkout', '-q', 'master');
  git(repo, 'tag', 'origin/master', base);
  const report = inspectRepository(repo);
  assert.equal(report.safeFastForward, true);
  assert.deepEqual(report.head.upstream, { ref: 'origin/master', ahead: 0, behind: 1 });
  assert.deepEqual(report.head.originMaster, { ref: 'origin/master', ahead: 0, behind: 1 });
  assert.match(report.recommendations.join('\n'), /git merge --ff-only refs\/remotes\/origin\/master/);
  assert.equal(git(repo, 'rev-parse', 'HEAD'), base);
  assert.equal(git(repo, 'rev-parse', 'refs/tags/origin/master'), base);
});

test('divergence, unpublished task and detached HEAD require attention without changing refs', t => {
  const { repo, base } = fixture(t);
  git(repo, 'checkout', '-q', '-b', 'remote-side'); writeFileSync(path.join(repo, 'remote.txt'), 'remote\n'); git(repo, 'add', '--', 'remote.txt'); commit(repo, 'remote');
  git(repo, 'update-ref', 'refs/remotes/origin/master', 'HEAD'); git(repo, 'checkout', '-q', 'master');
  writeFileSync(path.join(repo, 'local.txt'), 'local\n'); git(repo, 'add', '--', 'local.txt'); commit(repo, 'local');
  const report = inspectRepository(repo);
  assert.deepEqual(report.head.originMaster, { ref: 'origin/master', ahead: 1, behind: 1 }); assert.equal(report.safeFastForward, false); assert.equal(report.exitCode, 2);
  git(repo, 'checkout', '-q', '-b', 'codex/task'); assert.equal(inspectRepository(repo).exitCode, 2);
  assert.match(inspectRepository(repo).recommendations.join('\n'), /分叉/);
  git(repo, 'checkout', '-q', '--detach', base); assert.equal(inspectRepository(repo).head.branch, null); assert.equal(inspectRepository(repo).exitCode, 2);
});

test('a clean task branch ahead of master is pending publication, never a master fast-forward', t => {
  const { repo } = fixture(t);
  git(repo, 'checkout', '-q', '-b', 'codex/publish');
  git(repo, 'branch', '--set-upstream-to=origin/master', 'codex/publish');
  writeFileSync(path.join(repo, 'task.txt'), 'task\n'); git(repo, 'add', '--', 'task.txt'); commit(repo, 'task');
  const report = inspectRepository(repo);
  assert.deepEqual(report.workingTree, { tracked: 0, untrackedEntries: 0, conflicted: 0 });
  assert.equal(report.head.originMaster.ahead, 1); assert.equal(report.head.originMaster.behind, 0);
  assert.equal(report.exitCode, 2); assert.equal(report.safeFastForward, false);
  assert.match(report.recommendations.join('\n'), /仅推对应任务分支/);
});

test('real conflicted merge is detected and remains untouched', t => {
  const { repo } = fixture(t);
  git(repo, 'checkout', '-q', '-b', 'other'); writeFileSync(path.join(repo, 'tracked.txt'), 'other\n'); git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'other');
  git(repo, 'checkout', '-q', 'master'); writeFileSync(path.join(repo, 'tracked.txt'), 'master\n'); git(repo, 'add', '--', 'tracked.txt'); commit(repo, 'master');
  assert.throws(() => git(repo, '-c', 'user.name=Sync Fixture', '-c', 'user.email=sync@example.invalid', 'merge', 'other'));
  const before = git(repo, 'rev-parse', 'MERGE_HEAD'), report = inspectRepository(repo);
  assert.deepEqual(report.inProgress, ['merge']); assert.equal(report.workingTree.conflicted, 1); assert.equal(report.safeFastForward, false); assert.equal(report.exitCode, 2);
  assert.equal(git(repo, 'rev-parse', 'MERGE_HEAD'), before);
});

test('cherry-pick, rebase, revert, sequencer and either bisect marker are detected per worktree', t => {
  const { repo } = fixture(t);
  const gitDir = git(repo, 'rev-parse', '--absolute-git-dir');
  for (const [marker, name, directory] of [['CHERRY_PICK_HEAD', 'cherry-pick'], ['REVERT_HEAD', 'revert'], ['rebase-merge', 'rebase', true], ['rebase-apply', 'rebase', true], ['sequencer', 'sequencer', true], ['BISECT_START', 'bisect'], ['BISECT_LOG', 'bisect']]) {
    const target = path.join(gitDir, marker);
    if (directory) mkdirSync(target); else writeFileSync(target, 'fixture marker\n');
    assert.deepEqual(inspectRepository(repo).inProgress, [name]);
    if (directory) rmdirSync(target); else rmSync(target);
  }
});

test('fetch ignores configured refmaps and only updates origin tracking branches', () => {
  assert.ok(Object.isFrozen(FETCH_ARGS));
  assert.equal(FETCH_ARGS[0], 'fetch');
  for (const option of ['--no-prune', '--no-prune-tags', '--no-recurse-submodules', '--no-tags', '--refmap=']) assert.ok(FETCH_ARGS.includes(option));
  assert.deepEqual(FETCH_ARGS.filter(value => !value.startsWith('--')).slice(1), ['origin', '+refs/heads/*:refs/remotes/origin/*']);
  assert.equal(FETCH_ARGS.some(value => /:refs\/(heads|tags)\//.test(value)), false);
});

test('local-only fetch proves a hostile configured refspec cannot write local branches or tags', t => {
  const { repo, remote, base } = fixture(t);
  git(repo, 'checkout', '-q', '-b', 'remote-next');
  writeFileSync(path.join(repo, 'next.txt'), 'new remote\n'); git(repo, 'add', '--', 'next.txt'); commit(repo, 'new remote');
  const next = git(repo, 'rev-parse', 'HEAD');
  git(repo, 'push', '-q', remote, 'HEAD:refs/heads/master');
  git(repo, 'tag', 'remote-only'); git(repo, 'push', '-q', remote, 'refs/tags/remote-only'); git(repo, 'tag', '-d', 'remote-only');
  git(repo, 'checkout', '-q', 'master'); git(repo, 'branch', '-D', 'remote-next');
  git(repo, 'remote', 'set-url', 'origin', remote);
  git(repo, 'config', '--local', '--replace-all', 'remote.origin.fetch', '+refs/heads/*:refs/heads/unwanted/*');
  const before = git(repo, 'for-each-ref', '--format=%(refname) %(objectname)', 'refs/heads');
  git(repo, ...FETCH_ARGS);
  assert.equal(git(repo, 'for-each-ref', '--format=%(refname) %(objectname)', 'refs/heads'), before);
  assert.equal(git(repo, 'rev-parse', 'master'), base); assert.equal(git(repo, 'rev-parse', 'origin/master'), next);
  assert.equal(git(repo, 'tag', '--list'), '');
});

test('worktree summaries inspect each index and do not switch branches', t => {
  const { root, repo } = fixture(t), second = path.join(root, 'second');
  git(repo, 'worktree', 'add', '-q', '-b', 'codex/second', second);
  writeFileSync(path.join(second, 'tracked.txt'), 'second dirty\n');
  const report = syncStatus(repo, { worktrees: true });
  assert.equal(report.worktrees.length, 2); assert.equal(report.worktrees.find(value => value.head.branch === 'codex/second').workingTree.tracked, 1);
  assert.equal(report.exitCode, 2); assert.equal(git(repo, 'branch', '--show-current'), 'master'); assert.equal(git(second, 'branch', '--show-current'), 'codex/second');
});

test('GitHub identity rejects lookalikes and distinct push destinations while redacting credentials', t => {
  const { repo } = fixture(t);
  for (const value of [expected, 'git@github.com:SKYMIRRORA/orafo.git', 'ssh://git@github.com/SKYMIRRORA/orafo.git']) assert.equal(isExpectedOrigin(value), true, value);
  for (const value of ['https://github.com.evil.invalid/SKYMIRRORA/orafo.git', 'https://github.com/SKYMIRRORA/other.git', 'https://github.com/SKYMIRRORA/orafo.git?token=secret', 'ssh://root@github.com/SKYMIRRORA/orafo.git']) assert.equal(isExpectedOrigin(value), false, value);
  git(repo, 'remote', 'set-url', 'origin', 'https://private-user:private-token@github.com/SKYMIRRORA/orafo.git');
  git(repo, 'remote', 'set-url', '--push', 'origin', 'https://other-user:other-token@example.invalid/orafo.git?token=query-secret#fragment-secret');
  const result = cli(repo), report = JSON.parse(result.stdout);
  assert.equal(result.status, 2); assert.equal(report.origin.valid, false);
  assert.doesNotMatch(result.stdout + result.stderr, /private-user|private-token|other-user|other-token|query-secret|fragment-secret/);
  assert.match(report.origin.fetchUrls[0], /\[redacted\]/);
  assert.doesNotMatch(redactRemoteUrl('https://x:y@github.com/owner/repo?token=hidden'), /x:y|hidden/);
  assert.equal(redactRemoteUrl('https://user:part@tail@github.com/owner/repo'), 'https://[redacted]@github.com/owner/repo');
  assert.equal(redactRemoteUrl('private-token@other.example:owner/repo.git'), '[redacted]@other.example:owner/repo.git');
  assert.equal(redactRemoteUrl('private-token@tail@other.example:owner/repo.git'), '[redacted]@other.example:owner/repo.git');
  const fetchResult = cli(repo, '--fetch');
  assert.equal(fetchResult.status, 1); assert.match(JSON.parse(fetchResult.stdout).error, /拒绝 fetch/);
  assert.doesNotMatch(fetchResult.stdout + fetchResult.stderr, /private-user|private-token|other-user|other-token|query-secret|fragment-secret/);
});

test('wrong origin --fetch is refused before any network or fetch state change', t => {
  const { repo, remote } = fixture(t);
  git(repo, 'remote', 'set-url', 'origin', remote);
  const before = git(repo, 'for-each-ref', '--format=%(refname) %(objectname)');
  const fetchHead = path.join(git(repo, 'rev-parse', '--absolute-git-dir'), 'FETCH_HEAD');
  assert.equal(existsSync(fetchHead), false);
  const result = cli(repo, '--fetch'), report = JSON.parse(result.stdout);
  assert.equal(result.status, 1); assert.match(report.error, /拒绝 fetch/);
  assert.equal(git(repo, 'for-each-ref', '--format=%(refname) %(objectname)'), before);
  assert.equal(existsSync(fetchHead), false);
});

test('invalid invocation and non-repository errors are bounded JSON with exit one', t => {
  const { root, repo } = fixture(t);
  for (const result of [cli(repo, '--merge'), cli(root)]) { assert.equal(result.status, 1); assert.equal(JSON.parse(result.stdout).exitCode, 1); assert.ok(result.stdout.length < 1600); }
});

test('missing origin and missing upstream are actionable status, not a fetch attempt', t => {
  const { repo } = fixture(t);
  git(repo, 'remote', 'remove', 'origin');
  const result = cli(repo), report = JSON.parse(result.stdout);
  assert.equal(result.status, 2); assert.equal(report.origin.valid, false);
  assert.deepEqual(report.origin.fetchUrls, []); assert.equal(report.head.upstream, null);
  assert.equal(cli(repo, '--fetch').status, 1);
});
