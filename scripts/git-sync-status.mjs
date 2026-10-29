import { execFileSync } from 'node:child_process';
import { existsSync, realpathSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const EXPECTED = 'https://github.com/SKYMIRRORA/orafo.git';
const MAX_OUTPUT = 8 * 1024 * 1024;
export const FETCH_ARGS = Object.freeze([
  'fetch', '--no-prune', '--no-prune-tags', '--no-recurse-submodules', '--no-tags', '--refmap=',
  'origin', '+refs/heads/*:refs/remotes/origin/*',
]);

export function redactRemoteUrl(value) {
  return String(value)
    .replace(/([a-z][a-z0-9+.-]*:\/\/)([^\s/?#]+)/gi, (_, scheme, authority) => {
      const at = authority.lastIndexOf('@');
      return `${scheme}${at < 0 ? authority : `[redacted]@${authority.slice(at + 1)}`}`;
    })
    .replace(/([a-z][a-z0-9+.-]*:\/\/[^\s?#]+)[?#][^\s]*/gi, '$1?[redacted]')
    .replace(/(^|\s)([^\s/:]+)@([^\s/:]+:)/g, (_, prefix, user, host) => `${prefix}${user === 'git' ? 'git' : '[redacted]'}@${host}`)
    .replace(/[\u0000-\u0008\u000b-\u001f\u007f]/g, '?');
}

export function isExpectedOrigin(value) {
  if (/^git@github\.com:skymirrora\/orafo(?:\.git)?$/i.test(value)) return true;
  try {
    const url = new URL(value);
    return ['https:', 'ssh:'].includes(url.protocol) && url.hostname.toLowerCase() === 'github.com'
      && !url.port && !url.search && !url.hash
      && /^\/skymirrora\/orafo(?:\.git)?$/i.test(url.pathname)
      && (url.protocol !== 'ssh:' || (url.username === 'git' && !url.password));
  } catch { return false; }
}

function git(cwd, args, { optional = false, fetch = false } = {}) {
  try {
    return execFileSync('git', args, {
      cwd, encoding: 'utf8', windowsHide: true, maxBuffer: MAX_OUTPUT,
      timeout: fetch ? 45_000 : 15_000,
      env: { ...process.env, GIT_OPTIONAL_LOCKS: '0', GIT_TERMINAL_PROMPT: '0', GCM_INTERACTIVE: 'Never',
        GIT_TRACE: '0', GIT_TRACE_CURL: '0', GIT_CURL_VERBOSE: '0', GIT_TRACE_PACKET: '0' },
      stdio: ['ignore', 'pipe', 'pipe'],
    });
  } catch (error) {
    if (optional && Number.isInteger(error.status) && [1, 128].includes(error.status)) return null;
    const detail = redactRemoteUrl(String(error.stderr || error.code || 'Git command failed')).trim().slice(0, 1200);
    throw new Error(`git ${args[0]} 失败${detail ? `：${detail}` : ''}`);
  }
}

function compare(cwd, ref, label = ref) {
  if (git(cwd, ['rev-parse', '--verify', '--quiet', ref], { optional: true }) === null) return null;
  const values = git(cwd, ['rev-list', '--left-right', '--count', `${ref}...HEAD`]).trim().split(/\s+/).map(Number);
  if (values.length !== 2 || values.some(value => !Number.isSafeInteger(value) || value < 0)) throw new Error('Git ahead/behind 结果无效');
  return { ref: label, ahead: values[1], behind: values[0] };
}

function workingTree(cwd) {
  const entries = git(cwd, ['status', '--porcelain=v1', '-z', '--untracked-files=normal']).split('\0');
  let tracked = 0, untrackedEntries = 0, conflicted = 0;
  for (let i = 0; i < entries.length; i++) {
    if (!entries[i]) continue;
    const code = entries[i].slice(0, 2);
    if (code === '??') { untrackedEntries++; continue; }
    tracked++;
    if (['DD', 'AU', 'UD', 'UA', 'DU', 'AA', 'UU'].includes(code)) conflicted++;
    if (/[RC]/.test(code)) i++; // Porcelain -z includes a second path for renames/copies.
  }
  return { tracked, untrackedEntries, conflicted };
}

function operations(cwd) {
  return [
    ['merge', 'MERGE_HEAD'], ['cherry-pick', 'CHERRY_PICK_HEAD'], ['revert', 'REVERT_HEAD'],
    ['rebase', 'rebase-merge'], ['rebase', 'rebase-apply'], ['sequencer', 'sequencer'],
    ['bisect', 'BISECT_START'], ['bisect', 'BISECT_LOG'],
  ].filter(([, name]) => {
    const location = git(cwd, ['rev-parse', '--git-path', name]).trim();
    return existsSync(path.resolve(cwd, location));
  }).map(([name]) => name).filter((name, index, all) => all.indexOf(name) === index);
}

function origin(cwd) {
  const hasOrigin = git(cwd, ['remote']).trim().split(/\r?\n/).includes('origin');
  const urls = push => {
    if (!hasOrigin) return [];
    const output = git(cwd, ['remote', 'get-url', ...(push ? ['--push'] : []), '--all', 'origin'], { optional: true });
    return output === null ? [] : output.trim().split(/\r?\n/).filter(Boolean);
  };
  const fetchUrls = urls(false), pushUrls = urls(true);
  return {
    expected: EXPECTED,
    valid: fetchUrls.length === 1 && pushUrls.length === 1 && fetchUrls.every(isExpectedOrigin) && pushUrls.every(isExpectedOrigin),
    fetchUrls: fetchUrls.map(redactRemoteUrl), pushUrls: pushUrls.map(redactRemoteUrl),
  };
}

export function inspectRepository(directory = process.cwd()) {
  const requested = realpathSync(path.resolve(directory));
  const repository = realpathSync(path.resolve(git(requested, ['rev-parse', '--show-toplevel']).trim()));
  const commit = git(repository, ['rev-parse', '--verify', 'HEAD'], { optional: true })?.trim() ?? null;
  const branchRef = git(repository, ['symbolic-ref', '--quiet', 'HEAD'], { optional: true })?.trim() ?? null;
  const branch = branchRef?.startsWith('refs/heads/') ? branchRef.slice('refs/heads/'.length) : null;
  const upstreamRef = branchRef ? git(repository, ['for-each-ref', '--format=%(upstream)', branchRef]).trim() || null : null;
  // Short refs are ambiguous when a tag or local branch is named origin/master.
  // Compare exact namespaces; keep the ordinary remote label in the public report.
  const upstreamName = upstreamRef?.startsWith('refs/remotes/') ? upstreamRef.slice('refs/remotes/'.length) : upstreamRef;
  const upstream = commit && upstreamRef ? compare(repository, upstreamRef, upstreamName) : null;
  const originMaster = commit ? compare(repository, 'refs/remotes/origin/master', 'origin/master') : null;
  const remote = origin(repository), changes = workingTree(repository), inProgress = operations(repository);
  const reasons = [], recommendations = [];
  if (!remote.valid) reasons.push('origin 的拉取或推送地址不是唯一的 ORAFO GitHub 主仓');
  if (!commit) reasons.push('当前分支还没有提交');
  if (commit && !branch) reasons.push('当前为 detached HEAD');
  if (changes.tracked || changes.untrackedEntries) reasons.push('工作区有尚未归属或提交的改动');
  if (inProgress.length) reasons.push(`进行中的 Git 操作：${inProgress.join(', ')}`);
  if (changes.conflicted) reasons.push('索引包含未解决冲突');
  if (commit && !originMaster) reasons.push('尚无 origin/master 快照');
  if (!upstream) reasons.push('当前分支没有可读取的上游');
  if (upstream && !upstreamRef.startsWith('refs/remotes/origin/')) reasons.push('当前上游不在 GitHub origin，默认 pull 可能读取旧仓');
  if (branch === 'master' && upstreamRef !== 'refs/remotes/origin/master') reasons.push('master 上游不是 origin/master');
  if (upstream && (upstream.ahead || upstream.behind)) reasons.push(`当前分支相对上游待同步：领先 ${upstream.ahead}，落后 ${upstream.behind}`);
  if (originMaster && (originMaster.ahead || originMaster.behind)) reasons.push(`相对 GitHub master：独有 ${originMaster.ahead}，落后 ${originMaster.behind}`);
  const safeFastForward = branch === 'master' && remote.valid && upstreamRef === 'refs/remotes/origin/master'
    && !!originMaster && originMaster.ahead === 0 && originMaster.behind > 0
    && changes.tracked === 0 && changes.untrackedEntries === 0 && inProgress.length === 0;
  if (!remote.valid) recommendations.push('按固定接手交接核对远程配置；本命令不会修改配置或向此 origin 拉取。');
  if (changes.tracked || changes.untrackedEntries || inProgress.length) recommendations.push('保留当前目录与操作现场，辨认归属；需要最新源码时使用隔离副本继续。');
  if (safeFastForward) recommendations.push('当前 master 满足源码快进条件；先核对该目录没有承担部署，再由集成人执行 git merge --ff-only refs/remotes/origin/master。');
  else if (originMaster?.ahead && originMaster.behind) recommendations.push('本地与主线已分叉，按路径审阅并在隔离集成树正常合并；不要整目录覆盖。');
  else if (originMaster?.ahead) recommendations.push(branch === 'master' ? '本地主线存在待审阅发布提交，检查验证后正常推送。' : '任务分支存在待审阅发布成果，仅推对应任务分支，再按集成安排合入 master。');
  else if (originMaster?.behind) recommendations.push('任务分支落后主线，按该任务交接审阅更新；这不是默认 master 的快进指令。');
  if (!upstream) recommendations.push('核对任务与分支上游，勿将所有任务分支批量绑定到 master。');
  return {
    schemaVersion: 1, repository, origin: remote,
    head: { commit, branch, upstream, originMaster }, workingTree: changes, inProgress,
    safeFastForward, reasons, recommendations, exitCode: reasons.length ? 2 : 0,
    observation: '只反映本机当前 Git 快照；未拉取时不能证明远端最新，也不能证明另一台实体电脑或部署已同步。',
  };
}

export function syncStatus(directory, { fetch = false, worktrees = false } = {}) {
  let report = inspectRepository(directory);
  report.fetch = { requested: fetch, performed: false };
  if (fetch) {
    if (!report.origin.valid) throw new Error('拒绝 fetch：origin 拉取和推送必须唯一指向 ORAFO GitHub 主仓');
    git(report.repository, FETCH_ARGS, { fetch: true });
    report = { ...inspectRepository(directory), fetch: { requested: true, performed: true } };
  }
  if (worktrees) {
    const raw = git(report.repository, ['worktree', 'list', '--porcelain', '-z']);
    const directories = raw.split('\0').filter(value => value.startsWith('worktree ')).map(value => value.slice(9));
    report.worktrees = directories.map(directory => {
      try {
        const value = inspectRepository(directory);
        return { repository: value.repository, head: value.head, workingTree: value.workingTree, inProgress: value.inProgress,
          safeFastForward: value.safeFastForward, reasons: value.reasons, exitCode: value.exitCode };
      } catch (error) { return { repository: directory, error: redactRemoteUrl(error.message), exitCode: 1 }; }
    });
    if (report.worktrees.some(value => value.exitCode === 1)) report.exitCode = 1;
    else if (report.worktrees.some(value => value.exitCode === 2)) report.exitCode = 2;
  }
  return report;
}

export function formatStatus(report) {
  const lines = [
    `目录：${report.repository}`, `分支：${report.head.branch ?? '(detached)'} / ${report.head.commit?.slice(0, 12) ?? '(无提交)'}`,
    `origin：${report.origin.valid ? 'GitHub 主仓正确' : '需核对'}；fetch=${report.origin.fetchUrls.join(', ') || '(缺失)'}；push=${report.origin.pushUrls.join(', ') || '(缺失)'}`,
    `当前上游：${report.head.upstream ? `${report.head.upstream.ref}；领先 ${report.head.upstream.ahead} / 落后 ${report.head.upstream.behind}` : '(缺失)'}`,
    `GitHub master 快照：${report.head.originMaster ? `独有 ${report.head.originMaster.ahead} / 落后 ${report.head.originMaster.behind}` : '(缺失)'}`,
    `工作区：${report.workingTree.tracked} 条 tracked 改动，${report.workingTree.untrackedEntries} 个未跟踪入口，${report.workingTree.conflicted} 条冲突`,
    `源码可安全快进：${report.safeFastForward ? '是（尚需核部署占用）' : '否'}`,
    `本轮拉取：${report.fetch.performed ? '已仅 fetch origin' : '未执行'}`,
    ...report.reasons.map(value => `待处理：${value}`), ...report.recommendations.map(value => `建议：${value}`),
  ];
  for (const value of report.worktrees ?? []) lines.push(`工作树：${value.repository} | ${value.head?.branch ?? '(不可读)'} | ${value.error ?? `独有 ${value.head.originMaster?.ahead ?? '?'} / 落后 ${value.head.originMaster?.behind ?? '?'} | tracked ${value.workingTree.tracked} / 未跟踪入口 ${value.workingTree.untrackedEntries} | ${value.inProgress.join(', ') || '无进行中操作'}`} | exit ${value.exitCode}`);
  lines.push(report.observation);
  return `${lines.join('\n')}\n`;
}

function main() {
  const args = process.argv.slice(2), allowed = new Set(['--json', '--fetch', '--worktrees']);
  const json = args.includes('--json');
  try {
    if (args.some(value => !allowed.has(value))) throw new Error('只支持 --json、--fetch、--worktrees');
    const report = syncStatus(path.resolve(process.cwd()), { fetch: args.includes('--fetch'), worktrees: args.includes('--worktrees') });
    process.stdout.write(json ? `${JSON.stringify(report, null, 2)}\n` : formatStatus(report));
    process.exitCode = report.exitCode;
  } catch (error) {
    const message = redactRemoteUrl(error.message);
    if (json) process.stdout.write(`${JSON.stringify({ error: message, exitCode: 1 })}\n`);
    else process.stderr.write(`${message}\n`);
    process.exitCode = 1;
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
