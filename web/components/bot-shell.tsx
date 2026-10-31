"use client";
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { StudioShellModeSwitch } from '@/components/studio-shell-mode-switch';
import {
  BOT_ADMIN_CREATE_WIRING,
  botAdminCreateShouldPost,
  resolveBotAdminCreateState,
} from '@/lib/orafo/bot-admin-create';
import {
  BOT_ADMIN_LIST_WIRING,
  resolveBotAdminListState,
} from '@/lib/orafo/bot-admin-list';
import {
  BOT_SUPERVISE_DECISION_CONFLICT_COPY,
  BOT_SUPERVISE_DECISION_IDENTITY_COPY,
  BOT_SUPERVISE_OUTCOME_IDENTITY_COPY,
  BOT_SUPERVISE_DECISION_WIRING,
  BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
  BOT_SUPERVISE_ENQUEUE_WIRING,
  BOT_SUPERVISE_LIST_WIRING,
  BOT_SUPERVISE_OUTCOME_QUERY_WIRING,
  buildSuperviseOperationIdentity,
  isSuperviseOutcomeUnconfirmed,
  normalizeSuperviseDetailFields,
  resolveBotSuperviseDecisionControls,
  resolveBotSuperviseDetailState,
  resolveBotSuperviseEnqueueControls,
  resolveBotSuperviseListState,
  resolvePersistedDecisionSuccess,
  resolveRecoveredOutcomeSuccess,
  resolveSuperviseOutcomeQueryControls,
  shouldApplyRecoveredSuperviseOutcome,
  shouldApplySuperviseDetailRead,
  shouldQuerySuperviseOutcomeByIdentity,
  shouldReplaySuperviseDecisionAsRecovery,
  shouldSendSuperviseDecision,
  shouldSendSuperviseEnqueue,
  superviseDetailEnterImpliesDecision,
  type BotSuperviseDecisionAction,
  type BotSuperviseErrorKind,
  type BotSuperviseOperationIdentity,
} from '@/lib/orafo/bot-supervise';
import {
  BOT_LOCAL_ASSISTANT_WIRING,
  resolveBotLocalAssistantState,
} from '@/lib/orafo/bot-local-assistant';
import {
  botsApi,
  botsErrorCopy,
  classifyBotsError,
  type Bot,
  type BotsErrorKind,
} from '@/lib/orafo/bots-api';
import {
  acceptanceToSuperviseDetailFields,
  botAcceptancesApi,
  botAcceptancesToSuperviseErrorKind,
  classifyBotAcceptancesError,
  type BotAcceptance,
} from '@/lib/orafo/bot-acceptances-api';
import {
  BOT_DETAIL_EMPTY_NAME_COPY,
  botDetailKindFromUnknownError,
  botDetailShouldSave,
  botDetailStatusNote,
  resolveBotDetailSaveState,
  type BotDetailShellKind,
} from '@/lib/orafo/bot-detail';
import type { BotRoute, StudioShellMode, StudioShellModePersistKind } from '@/lib/orafo/studio-shell-mode';

function goHash(hash: string) {
  history.pushState(null, '', hash);
  window.dispatchEvent(new HashChangeEvent('hashchange'));
}

function ShellChrome(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
  children: ReactNode;
}) {
  return (
    <>
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} persistKind={props.persistKind} />
      {props.children}
    </>
  );
}

function useBotsList(enabled: boolean) {
  const [items, setItems] = useState<Bot[]>([]);
  const [loading, setLoading] = useState(enabled);
  const [error, setError] = useState<string | null>(null);
  const [errorKind, setErrorKind] = useState<BotsErrorKind | null>(null);

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    setErrorKind(null);
    botsApi
      .list()
      .then(out => {
        if (cancelled) return;
        setItems(out.items);
        setError(null);
        setErrorKind(null);
        setLoading(false);
      })
      .catch(err => {
        if (cancelled) return;
        // Clear rows on fail so empty success is never co-shown with 401/403/error.
        setItems([]);
        const kind = classifyBotsError(err);
        setErrorKind(kind);
        setError(botsErrorCopy(kind, 'list'));
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [enabled]);

  return { items, loading, error, errorKind, setItems };
}


function usePendingAcceptancesList(enabled: boolean) {
  const [items, setItems] = useState<BotAcceptance[]>([]);
  const [loading, setLoading] = useState(enabled);
  const [errorKind, setErrorKind] = useState<BotSuperviseErrorKind | null>(null);

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    setLoading(true);
    setErrorKind(null);
    botAcceptancesApi
      .listPending()
      .then(out => {
        if (cancelled) return;
        setItems(out.items);
        setLoading(false);
      })
      .catch(err => {
        if (cancelled) return;
        setErrorKind(botAcceptancesToSuperviseErrorKind(classifyBotAcceptancesError(err)));
        setItems([]);
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [enabled]);

  return { items, loading, errorKind };
}

/** P1-D: #bot-admin list/supervise — live GET /bots; empty≠fail≠401≠403; create always reachable. */
function BotAdminShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const live = BOT_ADMIN_LIST_WIRING === 'live';
  const { items, loading, error, errorKind } = useBotsList(live);
  const listUi = resolveBotAdminListState({
    wiring: BOT_ADMIN_LIST_WIRING,
    count: items.length,
    loading,
    error,
    errorKind,
  });

  return (
    <section data-bot-route="admin" aria-label="助手管理" data-list-wiring={BOT_ADMIN_LIST_WIRING}>
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>助手管理</h1>
          <div className="empty-state-actions" data-bot-admin-actions="">
            <button type="button" className="primary-button" onClick={() => goHash('#bot-admin/bots/new')}>
              新建助手
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin/supervise')}>
              待验收监督
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot')}>
              返回列表
            </button>
          </div>
        </header>
        {listUi && (
          <div
            className="empty-state"
            role={listUi.role}
            data-empty-state={listUi.state}
            data-list-state={listUi.state}
            data-bots-kind={listUi.state}
          >
            <h2>{listUi.title}</h2>
            <p>{listUi.copy}</p>
          </div>
        )}
        {!listUi && items.length > 0 && (
          <ul data-bot-admin-rows="">
            {items.map(bot => (
              <li key={bot.id}>
                <button type="button" className="secondary-button" onClick={() => goHash(`#bot/${bot.id}`)}>
                  {bot.name}
                </button>
                {bot.summary ? <p>{bot.summary}</p> : null}
              </li>
            ))}
          </ul>
        )}
      </ShellChrome>
    </section>
  );
}

/** P1-D: create form — live POST /bots; no fake success; return to admin list (detail is separate preview). */
function BotAdminCreateForm(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const [name, setName] = useState('');
  const [summary, setSummary] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const inFlight = useRef(false);
  const createUi = resolveBotAdminCreateState({ wiring: BOT_ADMIN_CREATE_WIRING, name, loading, error });

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    // Sync latch + shouldPost: React disabled= lags one paint; without this, rapid clicks duplicate POST.
    if (
      !botAdminCreateShouldPost({
        wiring: BOT_ADMIN_CREATE_WIRING,
        name,
        loading,
        inFlight: inFlight.current,
      })
    ) {
      return;
    }
    inFlight.current = true;
    setLoading(true);
    setError(null);
    const clientRequestId = crypto.randomUUID();
    botsApi
      .create({ name, summary, clientRequestId })
      .then(() => {
        // Keep latch until leave — success navigates away; do not clear for a second POST.
        setLoading(false);
        // Land on admin list so create is visibly persisted; detail preview is a separate #bot/:id route.
        goHash('#bot-admin');
      })
      .catch(err => {
        inFlight.current = false;
        setError(botsErrorCopy(classifyBotsError(err), 'create'));
        setLoading(false);
      });
  };

  return (
    <section data-bot-route="admin-new" aria-label="新建助手">
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>新建助手</h1>
        </header>
        <form onSubmit={onSubmit} data-bot-admin-create="" data-create-wiring={BOT_ADMIN_CREATE_WIRING}>
          <label>
            <span>名称</span>
            <input
              type="text"
              name="name"
              value={name}
              onChange={event => setName(event.target.value)}
              autoComplete="off"
            />
          </label>
          <label>
            <span>简介</span>
            <textarea
              name="summary"
              value={summary}
              onChange={event => setSummary(event.target.value)}
              rows={3}
            />
          </label>
          <div className="empty-state-actions">
            <button
              type="submit"
              className="primary-button"
              disabled={!createUi.canSubmit}
              aria-disabled={!createUi.canSubmit}
            >
              创建
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              返回管理
            </button>
          </div>
          {createUi.copy && (
            <p role="status" data-create-state={createUi.state}>
              {createUi.copy}
            </p>
          )}
        </form>
      </ShellChrome>
    </section>
  );
}

/** P1-D4: #bot/local-assistant — out-of-band; stays not-wired. */
function BotLocalAssistantShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const ui = resolveBotLocalAssistantState({ wiring: BOT_LOCAL_ASSISTANT_WIRING });

  return (
    <section
      data-bot-route="local-assistant"
      aria-label="本地助手"
      data-local-assistant-wiring={BOT_LOCAL_ASSISTANT_WIRING}
    >
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>本地助手</h1>
        </header>
        {ui && (
          <div
            className="empty-state"
            role={ui.role}
            data-empty-state={ui.state}
            data-local-assistant-state={ui.state}
          >
            <h2>{ui.title}</h2>
            <p>{ui.copy}</p>
            <div className="empty-state-actions">
              <button type="button" className="secondary-button" onClick={() => goHash('#bot')}>
                返回列表
              </button>
            </div>
          </div>
        )}
      </ShellChrome>
    </section>
  );
}

/** P0: #bot list — live GET /bots; local-assistant stays out-of-band sentinel. */
function BotListShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const live = BOT_ADMIN_LIST_WIRING === 'live';
  const { items, loading, error, errorKind } = useBotsList(live);
  const listUi = resolveBotAdminListState({
    wiring: BOT_ADMIN_LIST_WIRING,
    count: items.length,
    loading,
    error,
    errorKind,
  });

  return (
    <section data-bot-route="list" aria-label="助手" data-list-wiring={BOT_ADMIN_LIST_WIRING}>
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>助手</h1>
        </header>
        {listUi && (
          <div
            className="empty-state"
            role={listUi.role}
            data-empty-state={listUi.state}
            data-list-state={listUi.state}
            data-bots-kind={listUi.state}
          >
            <h2>{listUi.title}</h2>
            <p>{listUi.copy}</p>
            <div className="empty-state-actions">
              <button type="button" className="primary-button" onClick={() => goHash('#bot/local-assistant')}>
                本地助手
              </button>
              <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
                助手管理
              </button>
            </div>
          </div>
        )}
        {!listUi && items.length > 0 && (
          <>
            <ul data-bot-list-rows="">
              {items.map(bot => (
                <li key={bot.id}>
                  <button type="button" className="secondary-button" onClick={() => goHash(`#bot/${bot.id}`)}>
                    {bot.name}
                  </button>
                  {bot.summary ? <p>{bot.summary}</p> : null}
                </li>
              ))}
            </ul>
            <div className="empty-state-actions">
              <button type="button" className="primary-button" onClick={() => goHash('#bot/local-assistant')}>
                本地助手
              </button>
              <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
                助手管理
              </button>
            </div>
          </>
        )}
      </ShellChrome>
    </section>
  );
}

/** #bot/:id detail via GET + thin PATCH of open fields (name/summary/instructions). No messaging/goals invent. */
function BotDetailShell(props: {
  botId: string;
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const [bot, setBot] = useState<Bot | null>(null);
  const [kind, setKind] = useState<BotDetailShellKind>('loading');
  const [name, setName] = useState('');
  const [summary, setSummary] = useState('');
  const [instructions, setInstructions] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [saveKind, setSaveKind] = useState<BotsErrorKind | null>(null);
  const saveInFlight = useRef(false);
  const saveUi = resolveBotDetailSaveState({ name, saving, saveError });

  useEffect(() => {
    let cancelled = false;
    setKind('loading');
    setBot(null);
    setSaveError(null);
    setSaveKind(null);
    saveInFlight.current = false;
    botsApi
      .get(props.botId)
      .then(out => {
        if (cancelled) return;
        setBot(out);
        setName(out.name);
        setSummary(out.summary ?? '');
        setInstructions(out.instructions ?? '');
        setKind('shell');
      })
      .catch(err => {
        if (cancelled) return;
        setBot(null);
        setKind(botDetailKindFromUnknownError(err));
      });
    return () => {
      cancelled = true;
    };
  }, [props.botId]);

  async function onSave(event: FormEvent) {
    event.preventDefault();
    // Sync latch + shouldSave: React disabled= lags one paint; without this, rapid clicks duplicate PATCH.
    if (
      !bot ||
      !botDetailShouldSave({
        name,
        saving,
        inFlight: saveInFlight.current,
      })
    ) {
      if (bot && !name.trim()) {
        setSaveKind(null);
        setSaveError(BOT_DETAIL_EMPTY_NAME_COPY);
      }
      return;
    }
    saveInFlight.current = true;
    setSaving(true);
    setSaveError(null);
    setSaveKind(null);
    try {
      const updated = await botsApi.patch(bot.id, {
        name,
        summary,
        instructions,
      });
      setBot(updated);
      setName(updated.name);
      setSummary(updated.summary ?? '');
      setInstructions(updated.instructions ?? '');
    } catch (err) {
      const errKind = classifyBotsError(err);
      setSaveKind(errKind);
      setSaveError(botsErrorCopy(errKind, 'patch'));
    } finally {
      saveInFlight.current = false;
      setSaving(false);
    }
  }

  const title = bot?.name ?? '助手详情';
  const statusKind = kind !== 'loading' && kind !== 'shell' ? kind : null;

  return (
    <section data-bot-route="detail" aria-label="助手详情" data-bot-detail-kind={kind}>
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>{title}</h1>
          <div className="empty-state-actions">
            <button type="button" className="secondary-button" onClick={() => goHash('#bot')}>
              返回列表
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              助手管理
            </button>
          </div>
        </header>
        {kind === 'loading' && (
          <p role="status" data-bot-detail-kind="loading">
            正在读取助手…
          </p>
        )}
        {statusKind && (
          <div className="empty-state" role="status" data-bot-detail-kind={statusKind} data-empty-state={statusKind}>
            <h2>
              {statusKind === 'missing'
                ? '未找到助手'
                : statusKind === 'unauthorized'
                  ? '请先登录'
                  : statusKind === 'forbidden'
                    ? '当前无权访问'
                    : '读取失败'}
            </h2>
            <p>{botDetailStatusNote(statusKind)}</p>
          </div>
        )}
        {kind === 'shell' && bot && (
          <div data-bot-detail-preview="">
            <form data-bot-detail-edit="" onSubmit={onSave}>
              <label>
                名称
                <input
                  data-bot-detail-name-input=""
                  value={name}
                  maxLength={40}
                  required
                  onChange={e => setName(e.target.value)}
                  disabled={saving}
                />
              </label>
              <label>
                简介
                <textarea
                  data-bot-detail-summary-input=""
                  value={summary}
                  maxLength={500}
                  rows={3}
                  onChange={e => setSummary(e.target.value)}
                  disabled={saving}
                />
              </label>
              <label>
                说明
                <textarea
                  data-bot-detail-instructions-input=""
                  value={instructions}
                  maxLength={2000}
                  rows={6}
                  onChange={e => setInstructions(e.target.value)}
                  disabled={saving}
                />
              </label>
              <div className="empty-state-actions">
                <button
                  type="submit"
                  className="primary-button"
                  disabled={!saveUi.canSave}
                  aria-disabled={!saveUi.canSave}
                  data-bot-detail-save=""
                >
                  {saving ? '保存中…' : '保存'}
                </button>
              </div>
              {saveError && (
                <p
                  role="alert"
                  data-bot-detail-save-error=""
                  data-bot-detail-save-error-kind={saveKind ?? (saveUi.emptyName ? 'validation' : 'other')}
                >
                  {saveError}
                </p>
              )}
              {!saveError && saveUi.emptyName && (
                <p role="status" data-bot-detail-empty-name="">
                  {saveUi.copy}
                </p>
              )}
            </form>
            <p data-bot-detail-created="">创建于 {bot.createdAt}</p>
            <details data-bot-detail-scope="">
              <summary>编辑范围</summary>
              <p role="note" data-bot-detail-open-fields="">
                仅可编辑已开放字段（名称/简介/说明）。消息与目标面板尚未开通，不会假装已写入。
              </p>
            </details>
          </div>
        )}
      </ShellChrome>
    </section>
  );
}


/** WO-01 / P1-F: #bot-admin/supervise — live pending-acceptance list. Empty≠error; open≠decide. */
function BotSuperviseListShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const live = BOT_SUPERVISE_LIST_WIRING === 'live';
  const { items, loading, errorKind } = usePendingAcceptancesList(live);
  const listUi = resolveBotSuperviseListState({
    wiring: BOT_SUPERVISE_LIST_WIRING,
    count: items.length,
    loading,
    errorKind,
  });
  // Honest enqueue entry: production wiring is not-wired (no public create API).
  const enqueueUi = resolveBotSuperviseEnqueueControls({ wiring: BOT_SUPERVISE_ENQUEUE_WIRING });

  return (
    <section
      data-bot-route="admin-supervise"
      aria-label="待验收监督"
      data-supervise-list-wiring={BOT_SUPERVISE_LIST_WIRING}
      data-supervise-enqueue-wiring={BOT_SUPERVISE_ENQUEUE_WIRING}
    >
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>待验收监督</h1>
          <div className="empty-state-actions">
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              返回管理
            </button>
          </div>
        </header>
        {enqueueUi.showEntry && (
          <div
            className="empty-state"
            role={enqueueUi.role}
            data-supervise-enqueue=""
            data-supervise-enqueue-state={enqueueUi.state}
          >
            <h2>{enqueueUi.statusTitle}</h2>
            <p>{enqueueUi.statusCopy}</p>
            <div className="empty-state-actions">
              <button
                type="button"
                className="secondary-button"
                disabled={!enqueueUi.entryEnabled}
                aria-disabled={!enqueueUi.entryEnabled}
                data-supervise-enqueue-action=""
                onClick={() => {
                  // Not-wired: never POST. Live path reserved until public create contract exists.
                  if (!shouldSendSuperviseEnqueue({ wiring: BOT_SUPERVISE_ENQUEUE_WIRING, explicitEnqueue: true })) {
                    return;
                  }
                }}
              >
                {enqueueUi.entryLabel}
              </button>
            </div>
            <p role="note" data-supervise-enqueue-provenance="">
              pending 从哪来：公开创建／入队合同未接线；仅内部／测试 Insert 可写入 pending。不是 Decision/G-04。
            </p>
          </div>
        )}
        {listUi && (
          <div
            className="empty-state"
            role={listUi.role}
            data-empty-state={listUi.state}
            data-supervise-list-state={listUi.state}
          >
            <h2>{listUi.title}</h2>
            <p>{listUi.copy}</p>
            <p role="note" data-supervise-no-decision="">
              打开本页不会发送 accept/reject。Bot ID 默认不是监督对象 ID。
            </p>
          </div>
        )}
        {!listUi && items.length > 0 && (
          <ul data-supervise-pending-rows="">
            {items.map(row => (
              <li key={row.id}>
                <button
                  type="button"
                  className="secondary-button"
                  data-supervise-object-id={row.id}
                  onClick={() => goHash(`#bot-admin/supervise/${encodeURIComponent(row.id)}`)}
                >
                  {row.title || row.id}
                </button>
                {row.summary ? <p>{row.summary}</p> : null}
              </li>
            ))}
          </ul>
        )}
      </ShellChrome>
    </section>
  );
}

/** WO-01+WO-02+WO-03 / P1-F: live detail + Accept/Reject + lost-response original-op GET. Opening ≠ decide. */
function BotSuperviseDetailShell(props: {
  superviseId: string;
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  // Mount path: enter detail never implies a decision (WO-02 AC1).
  void superviseDetailEnterImpliesDecision();

  const live = BOT_SUPERVISE_LIST_WIRING === 'live';
  const generationRef = useRef(0);
  const [loading, setLoading] = useState(live);
  const [errorKind, setErrorKind] = useState<BotSuperviseErrorKind | null>(null);
  const [row, setRow] = useState<BotAcceptance | null>(null);
  const [payloadId, setPayloadId] = useState<string | null>(null);

  const [submitting, setSubmitting] = useState(false);
  const [decisionErrorKind, setDecisionErrorKind] = useState<BotSuperviseErrorKind | null>(null);
  const [decisionErrorCopy, setDecisionErrorCopy] = useState<string | null>(null);
  const [persistedSuccess, setPersistedSuccess] = useState<'accepted' | 'rejected' | null>(null);

  const [operationIdentity, setOperationIdentity] = useState<BotSuperviseOperationIdentity | null>(null);
  const [decideAttempted, setDecideAttempted] = useState(false);
  const [responseLostOrUnknown, setResponseLostOrUnknown] = useState(false);
  const [querying, setQuerying] = useState(false);
  const [queryErrorKind, setQueryErrorKind] = useState<BotSuperviseErrorKind | null>(null);
  const [queryErrorCopy, setQueryErrorCopy] = useState<string | null>(null);
  const [notFoundYet, setNotFoundYet] = useState(false);
  const [stillProcessing, setStillProcessing] = useState(false);
  const [recoveredSuccess, setRecoveredSuccess] = useState<'accepted' | 'rejected' | null>(null);

  useEffect(() => {
    if (!live) return;
    const selectedId = props.superviseId;
    generationRef.current += 1;
    const generation = generationRef.current;
    setLoading(true);
    setErrorKind(null);
    setRow(null);
    setPayloadId(null);
    setSubmitting(false);
    setDecisionErrorKind(null);
    setDecisionErrorCopy(null);
    setPersistedSuccess(null);
    setOperationIdentity(null);
    setDecideAttempted(false);
    setResponseLostOrUnknown(false);
    setQuerying(false);
    setQueryErrorKind(null);
    setQueryErrorCopy(null);
    setNotFoundYet(false);
    setStillProcessing(false);
    setRecoveredSuccess(null);

    botAcceptancesApi
      .get(selectedId)
      .then(out => {
        if (
          !shouldApplySuperviseDetailRead({
            generation,
            selectedId,
            settledGeneration: generationRef.current,
            settledId: selectedId,
          })
        ) {
          return;
        }
        setRow(out);
        setPayloadId(out.id);
        setLoading(false);
        if (out.status === 'accepted') setPersistedSuccess('accepted');
        else if (out.status === 'rejected') setPersistedSuccess('rejected');
      })
      .catch(err => {
        if (
          !shouldApplySuperviseDetailRead({
            generation,
            selectedId,
            settledGeneration: generationRef.current,
            settledId: selectedId,
          })
        ) {
          return;
        }
        setErrorKind(botAcceptancesToSuperviseErrorKind(classifyBotAcceptancesError(err)));
        setRow(null);
        setPayloadId(null);
        setLoading(false);
      });
  }, [live, props.superviseId]);

  const detailUi = resolveBotSuperviseDetailState({
    wiring: BOT_SUPERVISE_LIST_WIRING,
    selectedId: props.superviseId,
    loading,
    errorKind,
    hasPayload: Boolean(row),
    payloadId,
  });
  const fields = normalizeSuperviseDetailFields(
    row ? acceptanceToSuperviseDetailFields(row) : null,
    props.superviseId,
  );
  const alreadyDecided =
    Boolean(persistedSuccess) ||
    row?.status === 'accepted' ||
    row?.status === 'rejected';
  const decisionUi = resolveBotSuperviseDecisionControls({
    wiring: BOT_SUPERVISE_DECISION_WIRING,
    listWiring: BOT_SUPERVISE_LIST_WIRING,
    submitting,
    alreadyDecided: alreadyDecided && !persistedSuccess ? true : false,
    decidedAs:
      row?.status === 'accepted' ? 'accepted' : row?.status === 'rejected' ? 'rejected' : null,
    errorKind: decisionErrorKind,
    errorCopy: decisionErrorCopy,
    persistedSuccess,
  });
  const outcomeUnconfirmed = isSuperviseOutcomeUnconfirmed({
    decideAttempted,
    responseLostOrUnknown,
    confirmedOutcome: persistedSuccess ?? recoveredSuccess,
  });
  const outcomeUi = resolveSuperviseOutcomeQueryControls({
    wiring: BOT_SUPERVISE_OUTCOME_QUERY_WIRING,
    decisionWiring: BOT_SUPERVISE_DECISION_WIRING,
    listWiring: BOT_SUPERVISE_LIST_WIRING,
    identity: operationIdentity,
    outcomeUnconfirmed,
    querying,
    queryErrorKind,
    queryErrorCopy,
    notFoundYet,
    stillProcessing,
    recoveredSuccess,
  });

  const applyDecisionReceipt = (action: BotSuperviseDecisionAction, receipt: BotAcceptance) => {
    if (receipt.id !== props.superviseId) {
      setDecisionErrorKind('other');
      setDecisionErrorCopy(BOT_SUPERVISE_DECISION_IDENTITY_COPY);
      setResponseLostOrUnknown(false);
      return;
    }
    setRow(receipt);
    setPayloadId(receipt.id);
    const success = resolvePersistedDecisionSuccess({
      wiring: BOT_SUPERVISE_DECISION_WIRING,
      contractConfirmed: true,
      targetId: props.superviseId,
      receiptId: receipt.id,
      action,
      reReadStatus:
        receipt.status === 'accepted'
          ? 'accepted'
          : receipt.status === 'rejected'
            ? 'rejected'
            : receipt.status === 'pending'
              ? 'pending'
              : null,
    });
    if (success) {
      setPersistedSuccess(success);
      setDecisionErrorKind(null);
      setDecisionErrorCopy(null);
      setResponseLostOrUnknown(false);
      setRecoveredSuccess(null);
    } else if (receipt.status === 'pending') {
      setStillProcessing(true);
      setResponseLostOrUnknown(true);
    } else {
      setDecisionErrorKind('other');
      setDecisionErrorCopy(BOT_SUPERVISE_DECISION_IDENTITY_COPY);
    }
  };

  const runDecide = (action: BotSuperviseDecisionAction) => {
    if (
      !shouldSendSuperviseDecision({
        wiring: BOT_SUPERVISE_DECISION_WIRING,
        explicitAction: action,
        alreadyDecided: Boolean(persistedSuccess) || alreadyDecided,
      })
    ) {
      return;
    }
    const identity = buildSuperviseOperationIdentity({
      acceptanceId: props.superviseId,
      intendedAction: action,
    });
    if (!identity) return;
    setOperationIdentity(identity);
    setDecideAttempted(true);
    setSubmitting(true);
    setDecisionErrorKind(null);
    setDecisionErrorCopy(null);
    setResponseLostOrUnknown(false);
    setNotFoundYet(false);
    setStillProcessing(false);
    setQueryErrorKind(null);
    setQueryErrorCopy(null);

    const req =
      action === 'accept'
        ? botAcceptancesApi.accept(props.superviseId)
        : botAcceptancesApi.reject(props.superviseId);

    req
      .then(receipt => {
        setSubmitting(false);
        applyDecisionReceipt(action, receipt);
      })
      .catch(err => {
        setSubmitting(false);
        const kind = classifyBotAcceptancesError(err);
        if (kind === 'network') {
          setResponseLostOrUnknown(true);
          setDecisionErrorKind('network');
          setDecisionErrorCopy(null);
          return;
        }
        if (kind === 'conflict') {
          setDecisionErrorKind('other');
          setDecisionErrorCopy(BOT_SUPERVISE_DECISION_CONFLICT_COPY);
          setResponseLostOrUnknown(false);
          return;
        }
        setDecisionErrorKind(botAcceptancesToSuperviseErrorKind(kind));
        setDecisionErrorCopy(null);
        setResponseLostOrUnknown(false);
      });
  };

  const onAccept = () => {
    runDecide('accept');
  };

  const onReject = () => {
    runDecide('reject');
  };

  const onQueryOriginalOperation = () => {
    // Recovery is READ-only; never auto-replay write (WO-03 AC3/AC8).
    if (shouldReplaySuperviseDecisionAsRecovery()) {
      return;
    }
    if (
      !shouldQuerySuperviseOutcomeByIdentity({
        wiring: BOT_SUPERVISE_OUTCOME_QUERY_WIRING,
        identity: operationIdentity,
        explicitQuery: true,
      })
    ) {
      return;
    }
    const identity = operationIdentity;
    if (!identity) return;
    setQuerying(true);
    setQueryErrorKind(null);
    setQueryErrorCopy(null);
    setNotFoundYet(false);
    setStillProcessing(false);

    botAcceptancesApi
      .get(identity.acceptanceId)
      .then(receipt => {
        setQuerying(false);
        if (
          !shouldApplyRecoveredSuperviseOutcome({
            identity,
            currentSelectedId: props.superviseId,
            receiptId: receipt.id,
          })
        ) {
          setQueryErrorKind('other');
          setQueryErrorCopy(BOT_SUPERVISE_OUTCOME_IDENTITY_COPY);
          return;
        }
        const recovered = resolveRecoveredOutcomeSuccess({
          wiring: BOT_SUPERVISE_OUTCOME_QUERY_WIRING,
          identity,
          currentSelectedId: props.superviseId,
          receiptId: receipt.id,
          receiptStatus:
            receipt.status === 'accepted' || receipt.status === 'rejected' || receipt.status === 'pending'
              ? receipt.status
              : null,
          contractConfirmed: true,
        });
        setRow(receipt);
        setPayloadId(receipt.id);
        if (recovered) {
          setRecoveredSuccess(recovered);
          setPersistedSuccess(recovered);
          setResponseLostOrUnknown(false);
          setStillProcessing(false);
          setNotFoundYet(false);
          return;
        }
        if (receipt.status === 'pending') {
          setStillProcessing(true);
          setRecoveredSuccess(null);
          return;
        }
        setQueryErrorKind('other');
        setQueryErrorCopy(BOT_SUPERVISE_OUTCOME_IDENTITY_COPY);
      })
      .catch(err => {
        setQuerying(false);
        const kind = classifyBotAcceptancesError(err);
        if (kind === 'missing') {
          setNotFoundYet(true);
          setQueryErrorKind(null);
          return;
        }
        setQueryErrorKind(botAcceptancesToSuperviseErrorKind(kind));
        setQueryErrorCopy(null);
      });
  };

  return (
    <section
      data-bot-route="admin-supervise-detail"
      aria-label="验收详情"
      data-supervise-detail-wiring={BOT_SUPERVISE_LIST_WIRING}
      data-supervise-decision-wiring={BOT_SUPERVISE_DECISION_WIRING}
      data-supervise-outcome-query-wiring={BOT_SUPERVISE_OUTCOME_QUERY_WIRING}
      data-supervise-id={props.superviseId}
      data-supervise-enter-implies-decision="false"
    >
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>验收详情</h1>
          <div className="empty-state-actions">
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin/supervise')}>
              返回待验收
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              返回管理
            </button>
          </div>
        </header>
        <div
          className="empty-state"
          role={detailUi.role}
          data-empty-state={detailUi.state}
          data-supervise-detail-state={detailUi.state}
        >
          <h2>{detailUi.title}</h2>
          <p>{detailUi.copy}</p>
          <p role="note" data-supervise-no-decision="">
            打开详情、刷新、切换对象均不会发送 accept/reject。只有显式点击下方按钮才会尝试决定。
          </p>
        </div>
        {detailUi.showFields && (
          <dl data-supervise-detail-fields="">
            <div>
              <dt>监督对象 ID</dt>
              <dd data-field="objectId">{fields.objectId}</dd>
            </div>
            <div>
              <dt>任务状态</dt>
              <dd data-field="taskStatus">{fields.taskStatus}</dd>
            </div>
            <div>
              <dt>任务完成</dt>
              <dd data-field="taskComplete">{fields.taskComplete}</dd>
            </div>
            <div>
              <dt>验收状态</dt>
              <dd data-field="acceptanceStatus">{fields.acceptanceStatus}</dd>
            </div>
            <div>
              <dt>证据引用</dt>
              <dd data-field="evidenceRef">{fields.evidenceRef}</dd>
            </div>
          </dl>
        )}
        {!detailUi.showFields && (
          <p role="note" data-supervise-fields-hidden="">
            字段区未展示（{BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD}）。不会用 Bot 注册表 GET 冒充监督详情。
          </p>
        )}
        {decisionUi.showActions && (
          <div
            className="empty-state"
            role={decisionUi.role}
            data-supervise-decision-state={decisionUi.state}
            data-supervise-decision-may-show-success={decisionUi.mayShowPersistedSuccess ? 'true' : 'false'}
          >
            <h2>{decisionUi.statusTitle}</h2>
            <p>{decisionUi.statusCopy}</p>
            <div className="empty-state-actions" data-supervise-decision-actions="">
              <button
                type="button"
                className="primary-button"
                data-supervise-action="accept"
                disabled={!decisionUi.acceptEnabled}
                aria-disabled={!decisionUi.acceptEnabled}
                onClick={onAccept}
              >
                {decisionUi.acceptLabel}
              </button>
              <button
                type="button"
                className="secondary-button"
                data-supervise-action="reject"
                disabled={!decisionUi.rejectEnabled}
                aria-disabled={!decisionUi.rejectEnabled}
                onClick={onReject}
              >
                {decisionUi.rejectLabel}
              </button>
            </div>
            {!decisionUi.mayShowPersistedSuccess && (
              <p role="note" data-supervise-no-fake-accepted="">
                当前不会显示「已验收」成功态（未接线、错误或尚未合同确认回执时均如此）。
              </p>
            )}
          </div>
        )}
        {outcomeUi.showQueryAction && (
          <div
            className="empty-state"
            role={outcomeUi.role}
            data-supervise-outcome-state={outcomeUi.state}
            data-supervise-outcome-may-show-success={outcomeUi.mayShowPersistedSuccess ? 'true' : 'false'}
          >
            <h2>{outcomeUi.statusTitle}</h2>
            <p>{outcomeUi.statusCopy}</p>
            <div className="empty-state-actions" data-supervise-outcome-actions="">
              <button
                type="button"
                className="secondary-button"
                data-supervise-action="query-original-operation"
                disabled={!outcomeUi.queryEnabled}
                aria-disabled={!outcomeUi.queryEnabled}
                onClick={onQueryOriginalOperation}
              >
                {outcomeUi.queryLabel}
              </button>
            </div>
            <p role="note" data-supervise-no-replay-recovery="">
              丢响应后按原操作身份只读查询；不会自动重放 accept/reject，也不会另造操作 ID。
            </p>
            {!outcomeUi.mayShowPersistedSuccess && (
              <p role="note" data-supervise-outcome-no-fake="">
                结果未确认时不会假装已验收或已拒绝（未接线、查询失败或合同未满足时均如此）。
              </p>
            )}
          </div>
        )}
      </ShellChrome>
    </section>
  );
}

export function BotShell(props: {
  route: BotRoute;
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
  onOpenBotHome?: () => void;
}) {
  if (props.route.kind === 'admin') {
    return <BotAdminShell shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />;
  }

  if (props.route.kind === 'admin-new') {
    return <BotAdminCreateForm shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />;
  }

  if (props.route.kind === 'admin-supervise') {
    return (
      <BotSuperviseListShell
        shellMode={props.shellMode}
        onShellMode={props.onShellMode}
        persistKind={props.persistKind}
      />
    );
  }

  if (props.route.kind === 'admin-supervise-detail') {
    return (
      <BotSuperviseDetailShell
        superviseId={props.route.superviseId}
        shellMode={props.shellMode}
        onShellMode={props.onShellMode}
        persistKind={props.persistKind}
      />
    );
  }

  if (props.route.kind === 'local-assistant') {
    return <BotLocalAssistantShell shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />;
  }

  if (props.route.kind === 'detail') {
    return (
      <BotDetailShell
        botId={props.route.botId}
        shellMode={props.shellMode}
        onShellMode={props.onShellMode}
        persistKind={props.persistKind}
      />
    );
  }

  if (props.route.kind === 'not-open') {
    return (
      <section data-bot-route="not-open" aria-label="尚未开通">
        <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
          <div role="status">
            <h1>尚未开通</h1>
            <p>{props.route.hash}</p>
            {props.onOpenBotHome && (
              <button type="button" className="primary-button" onClick={props.onOpenBotHome}>返回助手</button>
            )}
          </div>
        </ShellChrome>
      </section>
    );
  }

  return (
    <BotListShell shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />
  );
}

/** Bot-mode #home entry: switch + enter #bot. No tip/banner. */
export function BotHomeEntry(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
  onEnterBot: () => void;
}) {
  return (
    <div data-bot-home-entry="">
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} persistKind={props.persistKind} />
      <section aria-label="助手入口">
        <h1>助手</h1>
        <button type="button" className="primary-button" onClick={props.onEnterBot}>进入助手</button>
      </section>
    </div>
  );
}
