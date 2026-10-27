import { execFileSync } from 'node:child_process';
import { existsSync, lstatSync, readFileSync, realpathSync } from 'node:fs';
import { hostname } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { redactRemoteUrl } from './git-sync-status.mjs';

const DEFAULT_PLAN = 'docs/development/plan.json';
const MASTER = 'refs/remotes/origin/master';
const MAX_BYTES = 1024 * 1024;
const SHA = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/;
const DATE = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,3})?(?:Z|[+-]\d\d:\d\d)$/;
const dispositions = new Set(['integrated', 'superseded', 'retain', 'active']);
const taskStates = new Set(['active', 'queued', 'blocked', 'completed']);

function text(value, label, max = 2000) {
  if (typeof value !== 'string' || !value.trim() || value.length > max || /[\u0000-\u001f\u007f]/.test(value)) throw new Error(`${label} 必须是有界的单行文字`);
  return value;
}

function date(value, label) {
  if (typeof value !== 'string' || !DATE.test(value) || !Number.isFinite(Date.parse(value))) throw new Error(`${label} 必须是包含时区的 ISO 时间`);
  return Date.parse(value);
}

function commit(value, label) {
  if (typeof value !== 'string' || !SHA.test(value)) throw new Error(`${label} 必须是完整的小写提交 SHA`);
  return value;
}

export function isFullBranchRef(value) {
  return typeof value === 'string' && value.length <= 1024
    && !/[\u0000-\u0020\u007f]/.test(value)
    && /^(?:refs\/heads|refs\/remotes\/origin)\/[^\s~^:?*\[\\]+$/u.test(value)
    && !value.includes('..') && !value.includes('//') && !value.includes('@{')
    && !value.endsWith('/') && !value.endsWith('.')
    && value.split('/').every(part => !part.startsWith('.') && !part.endsWith('.lock'));
}

export function isRepositoryPath(value) {
  return typeof value === 'string' && value.length > 0 && value.length <= 1024
    && !/[\u0000-\u001f\u007f\\:#?]/.test(value) && !path.posix.isAbsolute(value)
    && path.posix.normalize(value) === value && !value.split('/').some(part => !part || part === '..' || part === '.');
}

function documentPath(value, label) {
  if (!isRepositoryPath(value) || !value.endsWith('.md')) throw new Error(`${label} 必须是仓库内 Markdown 相对路径`);
}

function array(value, label, limit) {
  if (!Array.isArray(value) || value.length > limit) throw new Error(`${label} 必须是有界数组`);
}

export function validatePlan(plan) {
  if (!plan || typeof plan !== 'object' || Array.isArray(plan) || plan.schemaVersion !== 1) throw new Error('开发计划 schemaVersion 必须为 1');
  date(plan.updatedAt, 'updatedAt');
  const interval = plan.reviewIntervalDays ?? 7;
  if (!Number.isInteger(interval) || interval < 1 || interval > 30) throw new Error('reviewIntervalDays 必须为 1–30 天');
  documentPath(plan.requirements, 'requirements');
  array(plan.tasks, 'tasks', 500); array(plan.branchReviews, 'branchReviews', 2000);
  const taskIDs = new Set(), reviewRefs = new Set();
  for (const [i, review] of plan.branchReviews.entries()) {
    const field = `branchReviews[${i}]`;
    if (!review || typeof review !== 'object' || !isFullBranchRef(review.ref)) throw new Error(`${field}.ref 必须包含完整 Git 命名空间`);
    if (review.machine !== undefined) {
      text(review.machine, `${field}.machine`, 100);
      if (!review.ref.startsWith('refs/heads/')) throw new Error(`${field}.machine 只用于本地 refs/heads；origin 审阅使用全局记录`);
    }
    const reviewKey = `${review.machine ?? ''}\0${review.ref}`;
    if (reviewRefs.has(reviewKey)) throw new Error(`${field}.ref 在同一机器范围内重复`);
    reviewRefs.add(reviewKey); commit(review.commit, `${field}.commit`);
    if (!dispositions.has(review.disposition)) throw new Error(`${field}.disposition 无效`);
    text(review.reason, `${field}.reason`); date(review.reviewedAt, `${field}.reviewedAt`);
    documentPath(review.handoff, `${field}.handoff`);
  }
  for (const [i, task] of plan.tasks.entries()) {
    const field = `tasks[${i}]`;
    if (!task || typeof task !== 'object') throw new Error(`${field} 无效`);
    text(task.id, `${field}.id`, 100);
    if (!/^[A-Za-z0-9][A-Za-z0-9._-]*$/.test(task.id) || taskIDs.has(task.id)) throw new Error(`${field}.id 无效或重复`);
    taskIDs.add(task.id);
    if (!/^R-\d{4}-\d{2,}$/.test(task.requirement)) throw new Error(`${field}.requirement 必须指向原需求编号`);
    if (!taskStates.has(task.state)) throw new Error(`${field}.state 必须是 active、queued、blocked 或 completed 排程状态`);
    for (const key of ['owner', 'machine', 'nextAction']) text(task[key], `${field}.${key}`);
    if (task.state === 'blocked') {
      text(task.blocker, `${field}.blocker`); text(task.resumeWhen, `${field}.resumeWhen`);
    }
    if (!isFullBranchRef(task.branch)) throw new Error(`${field}.branch 必须包含完整 Git 命名空间`);
    documentPath(task.handoff, `${field}.handoff`); date(task.updatedAt, `${field}.updatedAt`);
    if (task.reviewBy !== undefined) date(task.reviewBy, `${field}.reviewBy`);
    if (task.sourceCommit !== undefined) commit(task.sourceCommit, `${field}.sourceCommit`);
    if (task.deliveryCommit !== undefined) {
      commit(task.deliveryCommit, `${field}.deliveryCommit`);
      if (!task.sourceCommit) throw new Error(`${field}.deliveryCommit 需要 sourceCommit`);
    }
    if (task.requiredReceivers !== undefined) {
      array(task.requiredReceivers, `${field}.requiredReceivers`, 20);
      const names = new Set();
      for (const machine of task.requiredReceivers) {
        text(machine, `${field}.requiredReceivers`, 100);
        if (names.has(machine)) throw new Error(`${field}.requiredReceivers 重复`);
        names.add(machine);
      }
    }
    if (task.acknowledgements !== undefined) {
      array(task.acknowledgements, `${field}.acknowledgements`, 40);
      const names = new Set();
      for (const ack of task.acknowledgements) {
        if (!ack || ack.kind !== 'source') throw new Error(`${field}.acknowledgements 只能登记 source 接收`);
        text(ack.machine, `${field}.acknowledgements.machine`, 100);
        if (names.has(ack.machine)) throw new Error(`${field}.acknowledgements.machine 重复`);
        names.add(ack.machine); commit(ack.commit, `${field}.acknowledgements.commit`); date(ack.receivedAt, `${field}.acknowledgements.receivedAt`);
      }
    }
    if (task.visibility !== undefined) {
      if (!task.visibility || typeof task.visibility.required !== 'boolean') throw new Error(`${field}.visibility.required 必须是布尔值`);
      if (task.visibility.evidence !== undefined) {
        documentPath(task.visibility.evidence, `${field}.visibility.evidence`);
        commit(task.visibility.sourceCommit, `${field}.visibility.sourceCommit`);
        date(task.visibility.observedAt, `${field}.visibility.observedAt`);
      }
    }
  }
  return plan;
}

// All repository observations are supplied explicitly, so this policy is testable
// without fetching, executing plan strings, or touching a working tree.
export function evaluatePlan(plan, snapshot, { now = new Date().toISOString() } = {}) {
  validatePlan(plan);
  const time = date(now, 'now'), interval = plan.reviewIntervalDays ?? 7;
  const blockers = [], warnings = [], branches = [], tasks = [];
  const add = (target, code, detail) => target.push({ code, ...detail });
  const hasDocument = (value, subject) => {
    if (!snapshot.pathExists(value)) add(blockers, 'missing-document', { subject, path: value });
  };
  hasDocument(plan.requirements, 'requirements');
  if (date(plan.updatedAt, 'updatedAt') > time + 5 * 60_000) add(blockers, 'future-plan-time', {});
  // Remote origin refs describe the shared GitHub namespace. Local heads belong
  // to one machine; an office master review must not attest the home master.
  const applicableReviews = plan.branchReviews.filter(value => !value.machine || value.machine === snapshot.machine);
  const reviews = new Map(applicableReviews.filter(value => !value.machine).map(value => [value.ref, value]));
  for (const review of applicableReviews) if (review.machine) reviews.set(review.ref, review);
  const refs = new Map(snapshot.refs.map(value => [value.ref, value.commit]));
  for (const review of reviews.values()) {
    hasDocument(review.handoff, review.ref);
    if (!refs.has(review.ref)) add(warnings, 'review-ref-not-observed', { ref: review.ref });
    if (date(review.reviewedAt, 'reviewedAt') > time + 5 * 60_000) add(blockers, 'future-review-time', { ref: review.ref });
  }
  for (const observed of snapshot.refs) {
    if (!isFullBranchRef(observed.ref) || !SHA.test(observed.commit)) throw new Error('Git 引用快照无效');
    const integrated = snapshot.isAncestor(observed.commit, snapshot.masterCommit);
    const review = reviews.get(observed.ref);
    const pinned = review?.commit === observed.commit;
    const result = { ...observed, integrated, reviewed: !!pinned, disposition: pinned ? review.disposition : null };
    branches.push(result);
    if (!integrated && !pinned) add(blockers, review ? 'branch-advanced-since-review' : 'unreviewed-branch', { ref: observed.ref, commit: observed.commit });
    if (!integrated && pinned && review.disposition === 'integrated') add(blockers, 'branch-integration-not-proven', { ref: observed.ref, commit: observed.commit });
    if (!integrated && pinned && time > date(review.reviewedAt, 'reviewedAt') + interval * 86400_000) add(warnings, 'branch-review-overdue', { ref: observed.ref });
    if (!integrated && pinned && review.disposition === 'active' && !plan.tasks.some(task => task.branch === observed.ref)) add(blockers, 'active-branch-without-task', { ref: observed.ref });
  }
  for (const task of plan.tasks) {
    const priorBlockers = blockers.length;
    hasDocument(task.handoff, task.id);
    if (!snapshot.requirementExists(task.requirement)) add(blockers, 'missing-authoritative-requirement', { task: task.id, requirement: task.requirement });
    if (task.owner === '待认领') add(warnings, 'task-owner-unassigned', { task: task.id });
    const due = task.reviewBy ? date(task.reviewBy, 'reviewBy') : date(task.updatedAt, 'updatedAt') + (task.state === 'active' ? 1 : interval) * 86400_000;
    if (date(task.updatedAt, 'updatedAt') > time + 5 * 60_000) add(blockers, 'future-task-time', { task: task.id });
    let sourceMerged = false, deliveryMerged = false;
    if (task.sourceCommit) {
      if (!snapshot.hasCommit(task.sourceCommit)) add(blockers, 'source-commit-unavailable', { task: task.id, commit: task.sourceCommit });
      else sourceMerged = snapshot.isAncestor(task.sourceCommit, snapshot.masterCommit);
    }
    if (task.deliveryCommit) {
      if (!snapshot.hasCommit(task.deliveryCommit)) add(blockers, 'delivery-commit-unavailable', { task: task.id, commit: task.deliveryCommit });
      else {
        deliveryMerged = snapshot.isAncestor(task.deliveryCommit, snapshot.masterCommit);
        if (!deliveryMerged || !snapshot.hasCommit(task.sourceCommit) || !snapshot.isAncestor(task.sourceCommit, task.deliveryCommit)) add(blockers, 'delivery-does-not-contain-source-on-master', { task: task.id });
        // A local plan or handoff may still be uncommitted. Receipts can only
        // complete the task after its source identity was actually delivered.
        if (typeof snapshot.hasTaskRecordAtCommit !== 'function' || snapshot.hasTaskRecordAtCommit(task.deliveryCommit, task) !== true) add(blockers, 'delivery-missing-task-record', { task: task.id, commit: task.deliveryCommit });
      }
    }
    const missingReceivers = [];
    const acks = new Map((task.acknowledgements ?? []).map(value => [value.machine, value]));
    for (const ack of acks.values()) {
      if (!task.deliveryCommit || ack.commit !== task.deliveryCommit) add(blockers, 'receiver-ack-wrong-delivery', { task: task.id, machine: ack.machine });
      if (date(ack.receivedAt, 'receivedAt') > time + 5 * 60_000) add(blockers, 'future-receiver-ack', { task: task.id, machine: ack.machine });
    }
    for (const machine of task.requiredReceivers ?? []) if (acks.get(machine)?.commit !== task.deliveryCommit || !task.deliveryCommit) missingReceivers.push(machine);
    const visibilityRequired = task.visibility?.required === true;
    let visibilityRecorded = false;
    if (task.visibility?.evidence) {
      hasDocument(task.visibility.evidence, `${task.id}:visibility`);
      visibilityRecorded = task.visibility.sourceCommit === task.sourceCommit;
      if (!visibilityRecorded) add(blockers, 'visibility-source-mismatch', { task: task.id });
      if (date(task.visibility.observedAt, 'observedAt') > time + 5 * 60_000) add(blockers, 'future-visibility-record', { task: task.id });
    }
    const recordedComplete = blockers.length === priorBlockers && !!task.deliveryCommit && deliveryMerged && sourceMerged && missingReceivers.length === 0 && (!visibilityRequired || visibilityRecorded);
    if (!recordedComplete && ['active', 'queued'].includes(task.state) && time > due) add(warnings, 'task-review-overdue', { task: task.id, reviewBy: new Date(due).toISOString() });
    if (task.state === 'completed' && !recordedComplete) add(warnings, 'completion-assertion-unverified', { task: task.id });
    if (task.deliveryCommit && missingReceivers.length) add(warnings, 'awaiting-source-receipt', { task: task.id, machines: missingReceivers });
    if (task.deliveryCommit && visibilityRequired && !visibilityRecorded) add(warnings, 'awaiting-visibility-evidence', { task: task.id });
    tasks.push({ id: task.id, requirement: task.requirement, state: task.state, owner: task.owner, machine: task.machine, branch: task.branch,
      handoff: task.handoff, nextAction: task.nextAction, reviewBy: new Date(due).toISOString(), sourceMerged, deliveryMerged,
      missingReceivers, visibilityRequired, visibilityRecorded, recordedComplete,
      ...(task.state === 'blocked' ? { blocker: task.blocker, resumeWhen: task.resumeWhen } : {}) });
  }
  return { schemaVersion: 1, observedAt: now, machine: snapshot.machine ?? null, masterRef: MASTER, masterCommit: snapshot.masterCommit,
    observedRefs: branches.length, branches, tasks, blockers, warnings, exitCode: blockers.length ? 2 : 0,
    observation: '仅检查本机已有 Git 引用、排程和已登记收据；陈旧提醒不等于阻断。source ACK 是待外部校验的陈述记录，本命令只核字段与 SHA；页面/服务部署与实际可见性须另核原交接证据；未 fetch 时不证明远端最新。' };
}

function git(repository, args, { optional = false } = {}) {
  try {
    return execFileSync('git', args, { cwd: repository, encoding: 'utf8', windowsHide: true, maxBuffer: 8 * MAX_BYTES, timeout: 15_000,
      stdio: ['ignore', 'pipe', 'pipe'], env: { ...process.env, GIT_OPTIONAL_LOCKS: '0', GIT_TERMINAL_PROMPT: '0', GCM_INTERACTIVE: 'Never',
        GIT_TRACE: '0', GIT_TRACE_CURL: '0', GIT_CURL_VERBOSE: '0', GIT_TRACE_PACKET: '0' } }).trim();
  } catch (error) {
    if (optional && Number.isInteger(error.status) && [1, 128].includes(error.status)) return null;
    throw new Error(`Git 只读检查失败：${args[0]}`);
  }
}

function inside(repository, relative, { mustExist = true } = {}) {
  if (!isRepositoryPath(relative)) throw new Error('计划路径必须位于当前仓库内');
  const target = path.resolve(repository, relative), relation = path.relative(repository, target);
  if (relation.startsWith(`..${path.sep}`) || relation === '..' || path.isAbsolute(relation)) throw new Error('计划路径超出仓库');
  if (!existsSync(target)) {
    if (mustExist) throw new Error('计划文件不存在');
    return null;
  }
  const resolved = realpathSync.native(target), actualRelation = path.relative(repository, resolved);
  if (actualRelation === '..' || actualRelation.startsWith(`..${path.sep}`) || path.isAbsolute(actualRelation)) throw new Error('计划文件链接超出仓库');
  if (!lstatSync(resolved).isFile()) throw new Error('计划路径必须是普通文件');
  return resolved;
}

export function inspectDevelopmentPlan(directory = process.cwd(), { planFile = DEFAULT_PLAN, now, validateOnly = false } = {}) {
  const requested = realpathSync.native(path.resolve(directory));
  const repository = realpathSync.native(git(requested, ['rev-parse', '--show-toplevel']));
  const filename = inside(repository, planFile);
  if (lstatSync(filename).size > MAX_BYTES) throw new Error('开发计划超过 1 MiB');
  let plan;
  try { plan = JSON.parse(readFileSync(filename, 'utf8')); } catch { throw new Error('开发计划不是有效 JSON'); }
  validatePlan(plan);
  const pathExists = value => !!inside(repository, value, { mustExist: false });
  const requirementsFile = inside(repository, plan.requirements);
  if (lstatSync(requirementsFile).size > 4 * MAX_BYTES) throw new Error('原需求台账超过 4 MiB');
  const requirementsText = readFileSync(requirementsFile, 'utf8');
  const requirementExists = value => new RegExp(`^\\s*\\|\\s*${value}\\s*\\|`, 'm').test(requirementsText);
  if (validateOnly) {
    const blockers = [];
    for (const review of plan.branchReviews) if (!pathExists(review.handoff)) blockers.push({ code: 'missing-document', subject: review.ref, path: review.handoff });
    for (const task of plan.tasks) {
      if (!pathExists(task.handoff)) blockers.push({ code: 'missing-document', subject: task.id, path: task.handoff });
      if (!requirementExists(task.requirement)) blockers.push({ code: 'missing-authoritative-requirement', task: task.id, requirement: task.requirement });
      if (task.visibility?.evidence && !pathExists(task.visibility.evidence)) blockers.push({ code: 'missing-document', subject: `${task.id}:visibility`, path: task.visibility.evidence });
    }
    return { schemaVersion: 1, mode: 'validate-only', repository, planFile, taskCount: plan.tasks.length, reviewedRefCount: plan.branchReviews.length,
      tasks: [], blockers, warnings: [], exitCode: blockers.length ? 2 : 0,
      observation: '仅校验排程结构、原需求编号与交接路径；不要求浅克隆包含全部 Git 引用，不判断源码已合并、真机接收或页面可见。' };
  }
  const masterCommit = git(repository, ['rev-parse', '--verify', '--quiet', `${MASTER}^{commit}`], { optional: true });
  if (!masterCommit || !SHA.test(masterCommit)) throw new Error('缺少准确的 refs/remotes/origin/master 提交快照；先按同步流程 fetch');
  const raw = git(repository, ['for-each-ref', '--format=%(refname)%00%(objectname)%00%(symref)', 'refs/heads/', 'refs/remotes/origin/']);
  const refs = raw.split(/\r?\n/).filter(Boolean).map(line => {
    const [ref, value, symref] = line.split('\0');
    return { ref, commit: value, symref };
  }).filter(value => !value.symref).map(({ ref, commit: value }) => ({ ref, commit: value }));
  const ancestry = new Map(), available = new Map(), deliveredPlans = new Map(), deliveredDocuments = new Map();
  const regularBlobAtCommit = (revision, document) => {
    const key = `${revision}:${document}`;
    if (!deliveredDocuments.has(key)) {
      const entry = git(repository, ['ls-tree', '-z', revision, '--', document], { optional: true });
      const records = entry?.split('\0').filter(Boolean) ?? [];
      const line = records.length === 1 ? records[0] : '';
      const tab = line.indexOf('\t'), metadata = line.slice(0, tab).split(' ');
      deliveredDocuments.set(key, tab > 0 && ['100644', '100755'].includes(metadata[0]) && metadata[1] === 'blob' && line.slice(tab + 1) === document);
    }
    return deliveredDocuments.get(key);
  };
  const snapshot = { refs, masterCommit, machine: hostname(),
    pathExists, requirementExists,
    hasCommit: value => {
      if (!available.has(value)) available.set(value, git(repository, ['cat-file', '-e', `${value}^{commit}`], { optional: true }) !== null);
      return available.get(value);
    },
    isAncestor: (ancestor, descendant) => {
      const key = `${ancestor}:${descendant}`;
      if (!ancestry.has(key)) ancestry.set(key, git(repository, ['merge-base', '--is-ancestor', ancestor, descendant], { optional: true }) !== null);
      return ancestry.get(key);
    },
    hasTaskRecordAtCommit: (revision, task) => {
      if (!regularBlobAtCommit(revision, task.handoff) || !regularBlobAtCommit(revision, planFile)) return false;
      if (!deliveredPlans.has(revision)) {
        const rawPlan = git(repository, ['show', `${revision}:${planFile}`], { optional: true });
        let value = null;
        if (rawPlan !== null && Buffer.byteLength(rawPlan, 'utf8') <= MAX_BYTES) {
          try { value = JSON.parse(rawPlan); } catch { /* Invalid historical records cannot prove delivery. */ }
        }
        deliveredPlans.set(revision, value);
      }
      const deliveredPlan = deliveredPlans.get(revision);
      if (deliveredPlan?.schemaVersion !== 1 || !Array.isArray(deliveredPlan.tasks)) return false;
      const matches = deliveredPlan.tasks.filter(value => value?.id === task.id);
      return matches.length === 1 && ['requirement', 'handoff', 'sourceCommit'].every(key => matches[0][key] === task[key]);
    } };
  return { ...evaluatePlan(plan, snapshot, { now }), repository, planFile };
}

export function formatDevelopmentPlan(report) {
  const lines = [`开发计划：${report.planFile}`, report.mode === 'validate-only' ? `仅验证结构：${report.taskCount} 项排程，${report.reviewedRefCount} 条审查快照` : `本机：${report.machine ?? '未提供'}；主线快照：${report.masterCommit}；已查 ${report.observedRefs} 条分支引用`,
    ...report.tasks.map(task => `任务 ${task.id} | 排程 ${task.state} | ${task.owner}@${task.machine} | 原需求 ${task.requirement} | 下次复核 ${task.reviewBy}\n  下一步：${task.nextAction}${task.state === 'blocked' ? `\n  阻碍：${task.blocker}\n  恢复条件：${task.resumeWhen}` : ''}\n  源码合入=${task.sourceMerged}；交付合入=${task.deliveryMerged}；待接收=${task.missingReceivers.join(',') || '无'}；页面证据=${task.visibilityRecorded ? '已登记，仍须核原证据' : task.visibilityRequired ? '待登记' : '本项未要求'}`),
    ...report.blockers.map(value => `阻断：${value.code} ${value.task ?? value.ref ?? value.subject ?? ''}`),
    ...report.warnings.map(value => `提醒：${value.code} ${value.task ?? value.ref ?? ''}`),
    `结果：${report.blockers.length} 项阻断，${report.warnings.length} 项提醒`, report.observation];
  return lines.map(redactRemoteUrl).join('\n') + '\n';
}

function safeJSON(value) {
  return JSON.stringify(value, (_key, item) => typeof item === 'string' ? redactRemoteUrl(item) : item, 2) + '\n';
}

function main() {
  const args = process.argv.slice(2), json = args.includes('--json');
  try {
    if (args.some(value => !['--check', '--validate-only', '--json'].includes(value)) || (args.includes('--check') && args.includes('--validate-only'))) throw new Error('支持 --check 或 --validate-only，以及 --json；此命令不 fetch、合并或部署');
    const report = inspectDevelopmentPlan(process.cwd(), { validateOnly: args.includes('--validate-only') });
    process.stdout.write(json ? safeJSON(report) : formatDevelopmentPlan(report));
    process.exitCode = report.exitCode;
  } catch (error) {
    const message = redactRemoteUrl(String(error.message)).slice(0, 1200);
    if (json) process.stdout.write(JSON.stringify({ error: message, exitCode: 1 }) + '\n');
    else process.stderr.write(message + '\n');
    process.exitCode = 1;
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
