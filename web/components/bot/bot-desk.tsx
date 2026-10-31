"use client";

import './bot-desk.css';

import { useCallback, useEffect, useState } from 'react';
import {
  BOT_TASK_STATUS_LABELS,
  allowedBotTaskTransitions,
  applyDecompose,
  createBotGoal,
  emptyBotBoard,
  stubBotChat,
  transitionBotGoal,
  transitionBotTask,
  type BotBoard,
  type BotChatMessage,
  type BotGoal,
  type BotTask,
  type BotTaskStatus,
} from '@/lib/orafo/bot-goal-task';
import {
  BOT_BOT_THREAD_LABELS,
  bindThreadGoalId,
  createMockBotBotThread,
  isThreadGoalBound,
  summarizeBotBotThread,
  type BotBotThread,
} from '@/lib/orafo/bot-bot-thread';
import { resolveBotDeskBoardState } from '@/lib/orafo/bot-desk-board-state';

function newId(prefix: string) {
  if (typeof crypto !== 'undefined' && crypto.randomUUID) return `${prefix}-${crypto.randomUUID()}`;
  return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function StatusBadge({ status }: { status: BotTaskStatus }) {
  return (
    <span className={`bot-desk-status is-${status}`} data-status={status}>
      {BOT_TASK_STATUS_LABELS[status]}
    </span>
  );
}

function TransitionButtons(props: {
  status: BotTaskStatus;
  onTransit: (next: BotTaskStatus, blockedReason?: string) => void;
  pendingBlocked: boolean;
  onAskBlocked: () => void;
}) {
  const nexts = allowedBotTaskTransitions(props.status);
  if (!nexts.length) return null;
  return (
    <div className="bot-desk-actions" data-transitions={props.status}>
      {nexts.map(next => (
        <button
          key={next}
          type="button"
          data-transit-to={next}
          disabled={props.pendingBlocked && next === 'blocked'}
          onClick={() => {
            if (next === 'blocked') {
              props.onAskBlocked();
              return;
            }
            props.onTransit(next);
          }}
        >
          → {BOT_TASK_STATUS_LABELS[next]}
        </button>
      ))}
    </div>
  );
}

export function BotDesk(props: {
  botId?: string | null;
  onClose?: () => void;
  onOpenDemoBot?: () => void;
  /**
   * Optional initial value for the local “demo admin expand” toggle.
   * Not real admin auth — honesty copy is shown in the UI.
   */
  demoAdminExpand?: boolean;
}) {
  const botId = (props.botId ?? '').trim();
  const [board, setBoard] = useState<BotBoard>(() => emptyBotBoard(botId || 'unset'));
  const [messages, setMessages] = useState<BotChatMessage[]>(() =>
    botId ? stubBotChat(botId) : [],
  );
  const [draft, setDraft] = useState('');
  const [goalTitle, setGoalTitle] = useState('');
  const [error, setError] = useState('');
  const [blockedTarget, setBlockedTarget] = useState<{ kind: 'goal' | 'task'; id: string } | null>(null);
  const [blockedReason, setBlockedReason] = useState('');
  /** Local demo toggle only — not real admin auth. Default collapsed for end users. */
  const [demoAdminExpand, setDemoAdminExpand] = useState(Boolean(props.demoAdminExpand));
  const [botBotThread, setBotBotThread] = useState<BotBotThread | null>(null);

  useEffect(() => {
    if (!botId) return;
    setBoard(emptyBotBoard(botId));
    setMessages(stubBotChat(botId));
    setBotBotThread(createMockBotBotThread({ ownerBotId: botId }));
    setError('');
    setBlockedTarget(null);
    setBlockedReason('');
    setDemoAdminExpand(Boolean(props.demoAdminExpand));
  }, [botId, props.demoAdminExpand]);

  const sendChat = useCallback(() => {
    const text = draft.trim();
    if (!text || !botId) return;
    const at = new Date().toISOString();
    setMessages(prev => [
      ...prev,
      { id: newId('u'), role: 'user', text, at },
      {
        id: newId('b'),
        role: 'bot',
        text: '已收到（本地占位回复）。请在右侧新建目标或点「规则拆解」。',
        at,
      },
    ]);
    setDraft('');
  }, [botId, draft]);

  const addGoal = useCallback(() => {
    const title = goalTitle.trim();
    if (!title) {
      setError('请先填写目标，空目标不会创建');
      return;
    }
    const g = createBotGoal({ id: newId('goal'), title });
    setBoard(prev => ({ ...prev, goals: [g, ...prev.goals] }));
    setGoalTitle('');
    setError('');
  }, [goalTitle]);

  const decompose = useCallback((goalId: string) => {
    try {
      setBoard(prev => applyDecompose(prev, goalId));
      setError('');
    } catch (e) {
      setError(e instanceof Error ? e.message : '拆解失败');
    }
  }, []);

  const applyBlocked = useCallback(() => {
    if (!blockedTarget) return;
    const reason = blockedReason.trim();
    if (!reason) {
      setError('受阻状态必须填写受阻原因');
      return;
    }
    try {
      setBoard(prev => {
        if (blockedTarget.kind === 'goal') {
          return {
            ...prev,
            goals: prev.goals.map(g =>
              g.id === blockedTarget.id
                ? transitionBotGoal(g, { status: 'blocked', blockedReason: reason })
                : g,
            ),
          };
        }
        return {
          ...prev,
          tasks: prev.tasks.map(t =>
            t.id === blockedTarget.id
              ? transitionBotTask(t, { status: 'blocked', blockedReason: reason })
              : t,
          ),
        };
      });
      setBlockedTarget(null);
      setBlockedReason('');
      setError('');
    } catch (e) {
      setError(e instanceof Error ? e.message : '状态切换失败');
    }
  }, [blockedReason, blockedTarget]);

  const transitGoal = useCallback((goal: BotGoal, next: BotTaskStatus) => {
    try {
      setBoard(prev => ({
        ...prev,
        goals: prev.goals.map(g => (g.id === goal.id ? transitionBotGoal(g, { status: next }) : g)),
      }));
      setError('');
    } catch (e) {
      setError(e instanceof Error ? e.message : '状态切换失败');
    }
  }, []);

  const transitTask = useCallback((task: BotTask, next: BotTaskStatus) => {
    try {
      setBoard(prev => ({
        ...prev,
        tasks: prev.tasks.map(t => (t.id === task.id ? transitionBotTask(t, { status: next }) : t)),
      }));
      setError('');
    } catch (e) {
      setError(e instanceof Error ? e.message : '状态切换失败');
    }
  }, []);

  if (!botId) {
    return (
      <section className="bot-desk" aria-label="Bot 模式" data-bot-desk="missing-id" data-board-state="missing-id">
        <header className="bot-desk-header">
          <div>
            <h1>Bot 工作台</h1>
            <p className="bot-desk-sub">需要 `#bot/:id` 才能打开对话与任务板。</p>
          </div>
          {props.onClose ? (
            <button type="button" className="secondary-button" onClick={props.onClose}>
              关闭
            </button>
          ) : null}
        </header>
        <div className="bot-desk-gate" role="status" data-empty-state="missing-bot-id">
          <h2>未指定 Bot</h2>
          <p>当前链接没有 Bot id，不会假装已连接助手。可打开本地演示 Bot 进行状态机点验。</p>
          {props.onOpenDemoBot ? (
            <button type="button" className="primary-button" onClick={props.onOpenDemoBot}>
              打开演示 Bot（local-assistant）
            </button>
          ) : null}
        </div>
      </section>
    );
  }

  return (
    <section
      className="bot-desk"
      aria-label="Bot 模式"
      data-bot-desk="ready"
      data-bot-id={botId}
      data-board-state={resolveBotDeskBoardState({ botId, goalCount: board.goals.length, error })}
    >
      <header className="bot-desk-header">
        <div>
          <h1>Bot 工作台</h1>
          <p className="bot-desk-sub">
            本地助手 <code>{botId}</code>
          </p>
          <details className="bot-desk-tip-stow" data-tip-stow="desk-chrome">
            <summary>工作台说明</summary>
            <p>左对话 / 右任务板 · 状态可点 · 拆解为规则占位（非模型）。</p>
          </details>
        </div>
        {props.onClose ? (
          <button type="button" className="secondary-button" onClick={props.onClose}>
            关闭
          </button>
        ) : null}
      </header>

      {error ? (
        <p className="bot-desk-error" role="alert" data-bot-error data-board-error-kind="local">
          {error}
        </p>
      ) : null}

      {blockedTarget ? (
        <div className="bot-desk-new" data-blocked-reason-form>
          <input
            className="bot-desk-reason-input"
            value={blockedReason}
            onChange={e => setBlockedReason(e.target.value)}
            placeholder="填写受阻原因（必填）"
            aria-label="受阻原因"
          />
          <button type="button" onClick={applyBlocked}>
            确认受阻
          </button>
          <button
            type="button"
            onClick={() => {
              setBlockedTarget(null);
              setBlockedReason('');
            }}
          >
            取消
          </button>
        </div>
      ) : null}

      <div className="bot-desk-split">
        <div className="bot-desk-pane" data-pane="chat">
          <h2 className="bot-desk-pane-title">与 Bot 对话（本地占位）</h2>
          <div className="bot-desk-chat">
            {messages.map(m => (
              <div key={m.id} className={`bot-desk-msg is-${m.role}`} data-role={m.role}>
                {m.text}
              </div>
            ))}
          </div>
          <div className="bot-desk-compose">
            <textarea
              value={draft}
              onChange={e => setDraft(e.target.value)}
              placeholder="输入消息…"
              aria-label="发送给 Bot"
              rows={2}
            />
            <button type="button" onClick={sendChat}>
              发送
            </button>
          </div>
        </div>

        <div className="bot-desk-pane" data-pane="tasks">
          <h2 className="bot-desk-pane-title">任务板 Goal → Task</h2>
          <div className="bot-desk-board">
            <div className="bot-desk-new">
              <input
                value={goalTitle}
                onChange={e => setGoalTitle(e.target.value)}
                placeholder="新建目标…"
                aria-label="新建目标"
              />
              <button type="button" onClick={addGoal} data-action="add-goal">
                添加目标
              </button>
            </div>

            {!board.goals.length ? (
              <div className="bot-desk-empty" role="status" data-empty-state="empty-board" data-board-state="empty">
                <h2>任务板为空</h2>
                <p>还没有目标。空板不是成功态——请先添加目标，再规则拆解子任务。</p>
              </div>
            ) : (
              board.goals.map(goal => {
                const childTasks = board.tasks.filter(t => t.parentGoalId === goal.id);
                return (
                  <article key={goal.id} className="bot-desk-goal" data-goal-id={goal.id} data-status={goal.status}>
                    <div className="bot-desk-goal-head">
                      <strong>{goal.title}</strong>
                      <StatusBadge status={goal.status} />
                    </div>
                    <p className="bot-desk-criteria">
                      成功标准：{goal.successCriteria.length ? goal.successCriteria.join('；') : '（无）'}
                    </p>
                    {goal.status === 'blocked' ? (
                      <p className="bot-desk-reason" data-blocked-reason>
                        受阻原因：{goal.blockedReason?.trim() || '（缺失——不视为成功）'}
                      </p>
                    ) : null}
                    <TransitionButtons
                      status={goal.status}
                      pendingBlocked={blockedTarget?.id === goal.id}
                      onAskBlocked={() => setBlockedTarget({ kind: 'goal', id: goal.id })}
                      onTransit={next => transitGoal(goal, next)}
                    />
                    <div className="bot-desk-actions">
                      <button
                        type="button"
                        data-action="decompose"
                        disabled={childTasks.length > 0}
                        onClick={() => decompose(goal.id)}
                      >
                        规则拆解（2–3 子任务）
                      </button>
                    </div>
                    {childTasks.length ? (
                      <ul className="bot-desk-tasks">
                        {childTasks.map(task => (
                          <li key={task.id} className="bot-desk-task" data-task-id={task.id} data-status={task.status}>
                            <div className="bot-desk-goal-head">
                              <span>{task.title}</span>
                              <StatusBadge status={task.status} />
                            </div>
                            <p className="bot-desk-criteria">
                              成功标准：{task.successCriteria.join('；') || '（无）'}
                            </p>
                            {task.status === 'blocked' ? (
                              <p className="bot-desk-reason" data-blocked-reason>
                                受阻原因：{task.blockedReason?.trim() || '（缺失——不视为成功）'}
                              </p>
                            ) : null}
                            <TransitionButtons
                              status={task.status}
                              pendingBlocked={blockedTarget?.id === task.id}
                              onAskBlocked={() => setBlockedTarget({ kind: 'task', id: task.id })}
                              onTransit={next => transitTask(task, next)}
                            />
                          </li>
                        ))}
                      </ul>
                    ) : null}
                  </article>
                );
              })
            )}

            <section
              className="bot-desk-botbot"
              data-bot-bot-thread
              data-expanded={demoAdminExpand ? 'admin-demo' : 'collapsed'}
              aria-label={BOT_BOT_THREAD_LABELS.sectionTitle}
            >
              <div className="bot-desk-botbot-head">
                <h3 className="bot-desk-botbot-title">{BOT_BOT_THREAD_LABELS.sectionTitle}</h3>
                <span className="bot-desk-botbot-badge" data-mock-badge>
                  {BOT_BOT_THREAD_LABELS.mockBadge}
                </span>
              </div>
              <p className="bot-desk-botbot-summary" data-thread-summary>
                {botBotThread
                  ? summarizeBotBotThread(botBotThread)
                  : BOT_BOT_THREAD_LABELS.summaryEmpty}
              </p>
              <details className="bot-desk-tip-stow" data-tip-stow="botbot-chrome">
                <summary>线程说明</summary>
                <p className="bot-desk-botbot-hint">{BOT_BOT_THREAD_LABELS.collapsedHint}</p>
              </details>
              <label className="bot-desk-botbot-toggle">
                <input
                  type="checkbox"
                  checked={demoAdminExpand}
                  onChange={e => setDemoAdminExpand(e.target.checked)}
                  data-demo-admin-expand
                />
                <span>{BOT_BOT_THREAD_LABELS.adminExpandDemo}</span>
              </label>
              <p className="bot-desk-botbot-honesty" data-admin-honesty>
                {BOT_BOT_THREAD_LABELS.adminExpandHonesty}
              </p>
              {demoAdminExpand && botBotThread ? (
                <div className="bot-desk-botbot-detail" data-thread-detail>
                  <div className="bot-desk-botbot-meta">
                    <span>
                      对端 <code>{botBotThread.peerBotId}</code>
                    </span>
                    <span data-goal-bind-state={isThreadGoalBound(botBotThread) ? 'bound' : 'unbound'}>
                      {isThreadGoalBound(botBotThread)
                        ? `${BOT_BOT_THREAD_LABELS.boundGoalPrefix} ${botBotThread.goalId}`
                        : BOT_BOT_THREAD_LABELS.unboundGoal}
                    </span>
                  </div>
                  <div className="bot-desk-botbot-bind">
                    <label>
                      绑定 goalId（可选）
                      <select
                        aria-label="绑定目标"
                        data-goal-bind-select
                        value={botBotThread.goalId ?? ''}
                        onChange={e => {
                          const value = e.target.value;
                          try {
                            setBotBotThread(prev =>
                              prev
                                ? bindThreadGoalId(prev, {
                                    goalId: value || null,
                                    knownGoalIds: board.goals.map(g => g.id),
                                  })
                                : prev,
                            );
                            setError('');
                          } catch (err) {
                            setError(err instanceof Error ? err.message : '绑定失败');
                          }
                        }}
                      >
                        <option value="">（未绑定）</option>
                        {board.goals.map(g => (
                          <option key={g.id} value={g.id}>
                            {g.title}
                          </option>
                        ))}
                      </select>
                    </label>
                    {!board.goals.length ? (
                      <p className="bot-desk-botbot-hint" data-goal-bind-empty>
                        任务板尚无目标，绑定列表为空（诚实空态，非失败）。
                      </p>
                    ) : null}
                  </div>
                  <ul className="bot-desk-botbot-messages" data-thread-messages>
                    {botBotThread.messages.length ? (
                      botBotThread.messages.map(m => (
                        <li
                          key={m.id}
                          className="bot-desk-botbot-msg"
                          data-from={m.fromBotId}
                          data-to={m.toBotId}
                        >
                          <div className="bot-desk-botbot-msg-meta">
                            <code>{m.fromBotId}</code>
                            <span>→</span>
                            <code>{m.toBotId}</code>
                            <time dateTime={m.at}>{m.at}</time>
                          </div>
                          <p>{m.text}</p>
                        </li>
                      ))
                    ) : (
                      <li className="bot-desk-botbot-hint" data-empty-messages>
                        {BOT_BOT_THREAD_LABELS.emptyMessages}
                      </li>
                    )}
                  </ul>
                </div>
              ) : null}
            </section>
          </div>
        </div>
      </div>
    </section>
  );
}
