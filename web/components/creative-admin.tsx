"use client";

import './creative-admin.css';

import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ADMIN_TASK_STATUS_HINTS,
  ADMIN_TASK_STATUS_LABELS,
  applyAdminTaskTransition,
  briefPlanLine,
  continueAdminTask,
  createAdminTask,
  type AdminTask,
  type AdminTaskStatus,
  adminTaskEventLabel,
} from '@/lib/orafo/admin-task';
import {
  ADMIN_TASK_UX_COPY,
  adminTaskApi,
  adminTaskErrorCopy,
  classifyAdminTaskError,
  isAdminTaskApiUnavailable,
  type AdminTaskErrorKind,
} from '@/lib/orafo/admin-task-api';

function newId() {
  if (typeof crypto !== 'undefined' && crypto.randomUUID) return crypto.randomUUID();
  return `task-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function StatusBadge({ status }: { status: AdminTaskStatus }) {
  return (
    <span className={`creative-admin-status is-${status}`} data-status={status}>
      {ADMIN_TASK_STATUS_LABELS[status]}
    </span>
  );
}

type PersistMode = 'api' | 'local' | 'loading' | 'blocked';

type GateKind = 'no_project' | 'no_permission' | 'not_logged_in' | null;

function GatePanel(props: {
  kind: Exclude<GateKind, null>;
  onPickProject?: () => void;
  onClose?: () => void;
}) {
  const copy =
    props.kind === 'no_project'
      ? ADMIN_TASK_UX_COPY.noProject
      : props.kind === 'no_permission'
        ? ADMIN_TASK_UX_COPY.noPermission
        : ADMIN_TASK_UX_COPY.notLoggedIn;
  return (
    <section
      className="creative-admin creative-admin-blocked"
      aria-label="创作管理员"
      data-creative-admin="p0"
      data-gate={props.kind}
      data-persist="blocked"
    >
      <header className="creative-admin-header">
        <div>
          <h1>创作管理员</h1>
          <p className="creative-admin-lead">用一句话说目标即可；进度像快递单。不管私事聊天——那是个人助手的事。</p>
        </div>
        {props.onClose ? (
          <button type="button" className="secondary-button" onClick={props.onClose}>
            关闭
          </button>
        ) : null}
      </header>
      <div className="creative-admin-gate" role="status" data-empty-state={props.kind}>
        <h2>{copy.title}</h2>
        <p>{copy.body}</p>
        {props.kind === 'no_project' && props.onPickProject ? (
          <button type="button" className="primary-button" onClick={props.onPickProject}>
            {ADMIN_TASK_UX_COPY.noProject.action}
          </button>
        ) : null}
      </div>
    </section>
  );
}

export function CreativeAdmin(props: {
  /** Real project id; empty/missing means no project context (do not fake workspace id). */
  projectId?: string;
  projectTitle?: string;
  namespace: string;
  initialTasks?: AdminTask[];
  onClose?: () => void;
  /** Explicit project presence; defaults from projectId. */
  hasProject?: boolean;
  /** Workspace owner (council / creative-admin write boundary). */
  isOwner?: boolean;
  /** Browser session signed in. Defaults true when mounted inside auth shell. */
  isAuthenticated?: boolean;
  onPickProject?: () => void;
}) {
  const hasProject = props.hasProject ?? Boolean(props.projectId?.trim());
  const isOwner = props.isOwner !== false;
  const isAuthenticated = props.isAuthenticated !== false;
  const gate: GateKind = !isAuthenticated ? 'not_logged_in' : !isOwner ? 'no_permission' : !hasProject ? 'no_project' : null;

  if (gate) {
    return <GatePanel kind={gate} onPickProject={props.onPickProject} onClose={props.onClose} />;
  }

  return <CreativeAdminWorkspace {...props} projectId={props.projectId!.trim()} />;
}

function CreativeAdminWorkspace(props: {
  projectId: string;
  projectTitle?: string;
  namespace: string;
  initialTasks?: AdminTask[];
  onClose?: () => void;
  onPickProject?: () => void;
}) {
  const projectId = props.projectId;
  const storageKey = `orafo:creative-admin:${props.namespace}:${projectId}`;
  const [tasks, setTasks] = useState<AdminTask[]>(() => props.initialTasks ?? []);
  const [goal, setGoal] = useState('');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [error, setError] = useState('');
  const [errorKind, setErrorKind] = useState<AdminTaskErrorKind | null>(null);
  const [planOpen, setPlanOpen] = useState(false);
  const [persistMode, setPersistMode] = useState<PersistMode>('loading');
  const [busy, setBusy] = useState(false);
  const [accessGate, setAccessGate] = useState<GateKind>(null);

  const persistLocal = useCallback(
    (next: AdminTask[]) => {
      setTasks(next);
      try {
        window.sessionStorage.setItem(storageKey, JSON.stringify(next));
      } catch {
        /* ignore quota */
      }
    },
    [storageKey],
  );

  const loadLocal = useCallback(() => {
    try {
      const raw = window.sessionStorage.getItem(storageKey);
      const parsed = raw ? (JSON.parse(raw) as AdminTask[]) : [];
      setTasks(Array.isArray(parsed) ? parsed : props.initialTasks ?? []);
    } catch {
      setTasks(props.initialTasks ?? []);
    }
  }, [storageKey, props.initialTasks]);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const listed = await adminTaskApi.list(projectId);
        if (cancelled) return;
        setTasks(listed.tasks);
        setPersistMode('api');
        setAccessGate(null);
        setErrorKind(null);
        try {
          window.sessionStorage.removeItem(storageKey);
        } catch {
          /* ignore */
        }
      } catch (e) {
        if (cancelled) return;
        const kind = classifyAdminTaskError(e);
        if (kind === 'unauthenticated') {
          setAccessGate('not_logged_in');
          setPersistMode('blocked');
          setErrorKind(kind);
          setError(adminTaskErrorCopy(kind));
          return;
        }
        if (kind === 'forbidden') {
          setAccessGate('no_permission');
          setPersistMode('blocked');
          setErrorKind(kind);
          setError(adminTaskErrorCopy(kind));
          return;
        }
        if (isAdminTaskApiUnavailable(e)) {
          loadLocal();
          setPersistMode('local');
          setErrorKind(kind);
          setError(kind === 'schema_missing' ? ADMIN_TASK_UX_COPY.schemaLocalFallback : '');
        } else {
          setError(e instanceof Error ? e.message : ADMIN_TASK_UX_COPY.loadFailed);
          setErrorKind(kind);
          setPersistMode('local');
          loadLocal();
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, props.initialTasks, storageKey, loadLocal]);

  const selected = useMemo(() => tasks.find(t => t.id === selectedId) ?? null, [tasks, selectedId]);

  const replaceTask = (next: AdminTask) => {
    const merged = [next, ...tasks.filter(t => t.id !== next.id)];
    if (persistMode === 'api') {
      setTasks(merged);
    } else {
      persistLocal(merged);
    }
  };

  const submitGoal = async () => {
    setError('');
    setErrorKind(null);
    const trimmed = goal.trim();
    if (!trimmed) {
      setError('请用一句话说出你的目标');
      setErrorKind('create_failed');
      return;
    }
    setBusy(true);
    try {
      if (persistMode === 'api') {
        const task = await adminTaskApi.create({ id: newId(), goal: trimmed, projectId });
        setTasks(prev => [task, ...prev.filter(t => t.id !== task.id)]);
        setGoal('');
        setSelectedId(task.id);
        setPlanOpen(false);
        return;
      }
      const task = createAdminTask({ id: newId(), goal: trimmed, projectId });
      persistLocal([task, ...tasks]);
      setGoal('');
      setSelectedId(task.id);
      setPlanOpen(false);
    } catch (e) {
      const kind = classifyAdminTaskError(e);
      if (persistMode === 'api' && isAdminTaskApiUnavailable(e)) {
        setPersistMode('local');
        try {
          const task = createAdminTask({ id: newId(), goal: trimmed, projectId });
          persistLocal([task, ...tasks]);
          setGoal('');
          setSelectedId(task.id);
          setPlanOpen(false);
          setErrorKind(kind);
          setError(kind === 'schema_missing' ? ADMIN_TASK_UX_COPY.schemaLocalFallback : '服务暂不可用，已改为仅本机会话暂存（不会跨设备保留）');
        } catch (localErr) {
          setErrorKind('create_failed');
          setError(localErr instanceof Error ? localErr.message : ADMIN_TASK_UX_COPY.createFailed);
        }
      } else if (kind === 'unauthenticated' || kind === 'forbidden') {
        setAccessGate(kind === 'unauthenticated' ? 'not_logged_in' : 'no_permission');
        setPersistMode('blocked');
        setErrorKind(kind);
        setError(adminTaskErrorCopy(kind));
      } else {
        setErrorKind(kind === 'other' ? 'create_failed' : kind);
        setError(e instanceof Error && e.message ? `${ADMIN_TASK_UX_COPY.createFailed}（${e.message}）` : ADMIN_TASK_UX_COPY.createFailed);
      }
    } finally {
      setBusy(false);
    }
  };

  const chooseOption = async (option: string) => {
    if (!selected) return;
    setError('');
    setBusy(true);
    try {
      if (persistMode === 'api') {
        const next = await adminTaskApi.continue(selected.id, { option });
        replaceTask(next);
        return;
      }
      const next = continueAdminTask(selected, { option });
      persistLocal(tasks.map(t => (t.id === next.id ? next : t)));
    } catch (e) {
      setError(e instanceof Error ? e.message : '续跑失败');
    } finally {
      setBusy(false);
    }
  };

  /** Owner/demo thin slice: advance four states for acceptance. Does NOT run a real agent dispatch loop. */
  const demoTransition = async (status: AdminTaskStatus) => {
    if (!selected || selected.status !== 'running') return;
    setError('');
    setBusy(true);
    try {
      const payload =
        status === 'needs_you'
          ? {
              status: 'needs_you' as const,
              summary: '发布还是先存草稿？这会影响别人是否看得到。',
              decisionOptions: ['先发布', '只存草稿', '先给我预览'],
            }
          : status === 'blocked'
            ? {
                status: 'blocked' as const,
                summary: '暂时走不下去',
                reason: '缺少导出权限',
                nextStep: '在设置里打开导出权限，或换一种导出方式',
              }
            : status === 'done'
              ? {
                  status: 'done' as const,
                  summary: '目标已完成，可以去试用',
                  howToTry: '打开工作台，按导出按钮下载结果',
                }
              : null;
      if (!payload) return;
      if (persistMode === 'api') {
        const next = await adminTaskApi.transition(selected.id, payload);
        replaceTask(next);
        return;
      }
      const next = applyAdminTaskTransition(selected, payload);
      persistLocal(tasks.map(t => (t.id === next.id ? next : t)));
    } catch (e) {
      setError(e instanceof Error ? e.message : '状态更新失败');
    } finally {
      setBusy(false);
    }
  };

  if (accessGate) {
    return <GatePanel kind={accessGate} onPickProject={props.onPickProject} onClose={props.onClose} />;
  }

  return (
    <section className="creative-admin" aria-label="创作管理员" data-creative-admin="p0" data-persist={persistMode} data-error-kind={errorKind ?? undefined}>
      <header className="creative-admin-header">
        <div>
          <h1>创作管理员</h1>
          <p className="creative-admin-lead">
            用一句话说目标即可；进度像快递单。不管私事聊天——那是个人助手的事。
            {props.projectTitle ? ` 当前项目：${props.projectTitle}` : null}
          </p>
          {persistMode === 'local' ? (
            <p className="creative-admin-persist-note" role="status" data-persist="local">
              {errorKind === 'schema_missing' ? ADMIN_TASK_UX_COPY.schemaLocalFallback : ADMIN_TASK_UX_COPY.localPersistNote}
            </p>
          ) : null}
        </div>
        {props.onClose ? (
          <button type="button" className="secondary-button" onClick={props.onClose}>
            关闭
          </button>
        ) : null}
      </header>

      <form
        className="creative-admin-compose"
        onSubmit={e => {
          e.preventDefault();
          void submitGoal();
        }}
      >
        <label className="creative-admin-label" htmlFor="creative-admin-goal">
          你的目标
        </label>
        <textarea
          id="creative-admin-goal"
          value={goal}
          onChange={e => setGoal(e.target.value)}
          rows={2}
          placeholder="例如：把海报导出修好并验收"
          maxLength={500}
          disabled={busy || persistMode === 'loading'}
        />
        <button type="submit" className="primary-button" disabled={busy || persistMode === 'loading'}>
          开始推进
        </button>
      </form>
      {error ? (
        <p className="creative-admin-error" role="alert" data-error-kind={errorKind ?? 'other'}>
          {error}
        </p>
      ) : null}

      <div className="creative-admin-body">
        <ul className="creative-admin-list" aria-label="任务列表">
          {persistMode === 'loading' ? <li className="creative-admin-empty">正在加载任务…</li> : null}
          {persistMode !== 'loading' && tasks.length === 0 ? (
            <li className="creative-admin-empty" data-empty-state="empty_list">
              {ADMIN_TASK_UX_COPY.emptyList}
            </li>
          ) : null}
          {tasks.map(task => (
            <li key={task.id}>
              <button
                type="button"
                className={`creative-admin-list-item${selectedId === task.id ? ' is-active' : ''}`}
                onClick={() => {
                  setSelectedId(task.id);
                  setPlanOpen(false);
                }}
              >
                <StatusBadge status={task.status} />
                <span className="creative-admin-list-goal">{task.goal}</span>
                <span className="creative-admin-list-hint">{ADMIN_TASK_STATUS_HINTS[task.status]}</span>
                <span className="creative-admin-list-summary">{task.summary}</span>
              </button>
            </li>
          ))}
        </ul>

        <div className="creative-admin-detail" aria-live="polite">
          {!selected ? (
            <p className="creative-admin-empty">选中左侧任务查看进度与行动历史。</p>
          ) : (
            <>
              <div className="creative-admin-detail-head">
                <StatusBadge status={selected.status} />
                <h2>{selected.goal}</h2>
              </div>
              <p>{selected.summary}</p>

              <details
                className="creative-admin-plan"
                open={planOpen}
                onToggle={e => setPlanOpen((e.target as HTMLDetailsElement).open)}
              >
                <summary>执行计划</summary>
                <p>{briefPlanLine(selected)}</p>
              </details>

              {selected.status === 'needs_you' && selected.decisionOptions ? (
                <div className="creative-admin-decision" data-decision-card="needs_you">
                  <h3>要你拍板</h3>
                  <p>选一个方向后继续推进。</p>
                  <div className="creative-admin-options">
                    {selected.decisionOptions.map(option => (
                      <button key={option} type="button" className="primary-button" disabled={busy} onClick={() => void chooseOption(option)}>
                        {option}
                      </button>
                    ))}
                  </div>
                </div>
              ) : null}

              {selected.status === 'blocked' ? (
                <div className="creative-admin-decision" data-decision-card="blocked">
                  <h3>卡住了</h3>
                  <p>
                    <strong>原因：</strong>
                    {selected.reason}
                  </p>
                  <p>
                    <strong>下一步：</strong>
                    {selected.nextStep}
                  </p>
                  <div className="creative-admin-options">
                    <button type="button" className="primary-button" disabled={busy} onClick={() => void chooseOption('换一种做法继续')}>
                      换一种做法继续
                    </button>
                    <button type="button" className="secondary-button" disabled={busy} onClick={() => void chooseOption('先暂停，稍后再试')}>
                      先暂停，稍后再试
                    </button>
                  </div>
                </div>
              ) : null}

              {selected.status === 'done' ? (
                <div className="creative-admin-done">
                  <h3>可以试用了</h3>
                  <p>{selected.howToTry}</p>
                </div>
              ) : null}

              {selected.status === 'running' ? (
                <div
                  className="creative-admin-demo"
                  aria-label="Owner 演示状态迁移（非真实智能体闭环）"
                  data-demo-path="owner-transition"
                  data-agent-loop="false"
                >
                  <div className="creative-admin-demo-copy">
                    <span className="creative-admin-demo-label">Owner / 演示路径（验收用）</span>
                    <p className="creative-admin-demo-note" role="note">
                      这里只是人工推进四态，不是真实智能体派工或自动执行闭环。
                    </p>
                  </div>
                  <button type="button" className="secondary-button" disabled={busy} onClick={() => void demoTransition('needs_you')}>
                    演示：要你拍板
                  </button>
                  <button type="button" className="secondary-button" disabled={busy} onClick={() => void demoTransition('blocked')}>
                    演示：卡住
                  </button>
                  <button type="button" className="secondary-button" disabled={busy} onClick={() => void demoTransition('done')}>
                    演示：完成
                  </button>
                </div>
              ) : null}

              <section className="creative-admin-history" aria-label="行动历史">
                <h3>行动历史</h3>
                <ol>
                  {[...selected.events].reverse().map(event => (
                    <li key={event.id}>
                      <span className="creative-admin-event-type">{adminTaskEventLabel(event.type)}</span>
                      <span className="creative-admin-event-summary">{event.summary}</span>
                      <time dateTime={event.at}>{new Date(event.at).toLocaleString('zh-CN', { timeZone: 'Asia/Singapore' })}</time>
                    </li>
                  ))}
                </ol>
              </section>
            </>
          )}
        </div>
      </div>
    </section>
  );
}

/** Compact needs_you card for mounting on council surface. */
export function CreativeAdminNeedsYouCard(props: {
  task: AdminTask;
  onChoose: (option: string) => void;
}) {
  if (props.task.status !== 'needs_you' || !props.task.decisionOptions?.length) return null;
  return (
    <aside className="creative-admin-decision creative-admin-council-card" data-decision-card="needs_you" aria-label="创作管理员请你拍板">
      <h3>创作管理员 · 要你拍板</h3>
      <p>{props.task.summary}</p>
      <div className="creative-admin-options">
        {props.task.decisionOptions.map(option => (
          <button key={option} type="button" className="primary-button" onClick={() => props.onChoose(option)}>
            {option}
          </button>
        ))}
      </div>
    </aside>
  );
}

export function loadCreativeAdminTasks(namespace: string, projectId?: string): AdminTask[] {
  if (typeof window === 'undefined') return [];
  try {
    const key = projectId ? `orafo:creative-admin:${namespace}:${projectId}` : `orafo:creative-admin:${namespace}`;
    const raw = window.sessionStorage.getItem(key);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as AdminTask[];
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

export function saveCreativeAdminTasks(namespace: string, tasks: AdminTask[], projectId?: string) {
  if (typeof window === 'undefined') return;
  try {
    const key = projectId ? `orafo:creative-admin:${namespace}:${projectId}` : `orafo:creative-admin:${namespace}`;
    window.sessionStorage.setItem(key, JSON.stringify(tasks));
  } catch {
    /* ignore */
  }
}

export function listNeedsYouAdminTasks(namespace: string, projectId?: string): AdminTask[] {
  return loadCreativeAdminTasks(namespace, projectId).filter(task => task.status === 'needs_you');
}
