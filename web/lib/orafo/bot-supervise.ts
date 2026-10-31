/**
 * WO-01 / P1-F: read-only supervise (pending-acceptance) list + acceptance detail honesty.
 * WO-02 / P1-F: explicit Accept/Reject + persistent re-read honesty (appended below).
 *
 * Desk evidence (Bot WT tip atop WO-01, 2026-10-31 Asia/Singapore):
 * - Bots registry EXISTS: GET/POST /bots, GET/PATCH /bots/:id (creator-private registry only).
 * - No pending-acceptance / supervise-object list or detail endpoint, OpenAPI path, or store.
 * - No bot-acceptances decide API (GET /api/v1/bot-acceptances NOT invented this run).
 * - Bot id MUST NOT be treated as supervise/acceptance object id by default (A19 WO-01 AC3).
 * Decision: list + decision wiring = not-wired (honest STUB). Never invent Decision/G-04/payment,
 * never GET /bots as a stand-in for 待验收, never fake zero-records or fake 「已验收」.
 */

/** live reserved for when WO-12 + real supervise API exist; production stays not-wired. */
export type BotSuperviseListWiring = 'not-wired' | 'live';

export const BOT_SUPERVISE_LIST_WIRING: BotSuperviseListWiring = 'not-wired';

/**
 * List UI phases. Only success zero-records may show 「暂无待验收」.
 * not-wired / loading / unauthorized / network / service are NEVER that copy.
 */
export type BotSuperviseListUiState =
  | 'not-wired'
  | 'loading'
  | 'unauthorized'
  | 'network'
  | 'service'
  | 'zero';

export type BotSuperviseErrorKind = 'unauthorized' | 'network' | 'service' | 'missing' | 'other';

export type BotSuperviseListResolved = {
  state: BotSuperviseListUiState;
  title: string;
  copy: string;
  role: 'status' | 'alert';
};

export const BOT_SUPERVISE_LIST_NOT_WIRED_COPY =
  '待验收监督列表接口尚未接线。这不是空队列，也不是读取失败，也不是「暂无待验收」。';

export const BOT_SUPERVISE_LIST_ZERO_COPY =
  '当前没有待验收对象。这不是读取失败，也不是权限不足或未接线。';

export const BOT_SUPERVISE_LIST_UNAUTHORIZED_COPY =
  '当前会话无权读取待验收监督列表（或未登录）。不会假装已列出或已空。';

export const BOT_SUPERVISE_LIST_NETWORK_COPY =
  '网络异常，待验收监督列表暂时读不出来。不会回退成示例或「暂无待验收」。';

export const BOT_SUPERVISE_LIST_SERVICE_COPY =
  '服务异常，待验收监督列表暂时读不出来。不会回退成示例或「暂无待验收」。';

export function resolveBotSuperviseListState(input: {
  wiring?: BotSuperviseListWiring;
  count?: number;
  loading?: boolean;
  errorKind?: BotSuperviseErrorKind | null;
  errorCopy?: string | null;
}): BotSuperviseListResolved | null {
  const wiring = input.wiring ?? BOT_SUPERVISE_LIST_WIRING;
  if (wiring === 'not-wired') {
    return {
      state: 'not-wired',
      title: '待验收列表尚未接线',
      copy: BOT_SUPERVISE_LIST_NOT_WIRED_COPY,
      role: 'status',
    };
  }
  if (input.loading) {
    return {
      state: 'loading',
      title: '正在读取待验收…',
      copy: '正在读取监督队列。打开或刷新不会发送 accept/reject。',
      role: 'status',
    };
  }
  if (input.errorKind === 'unauthorized') {
    return {
      state: 'unauthorized',
      title: '无权读取待验收',
      copy: input.errorCopy ?? BOT_SUPERVISE_LIST_UNAUTHORIZED_COPY,
      role: 'alert',
    };
  }
  if (input.errorKind === 'network') {
    return {
      state: 'network',
      title: '网络异常',
      copy: input.errorCopy ?? BOT_SUPERVISE_LIST_NETWORK_COPY,
      role: 'alert',
    };
  }
  if (input.errorKind) {
    return {
      state: 'service',
      title: '服务异常',
      copy: input.errorCopy ?? BOT_SUPERVISE_LIST_SERVICE_COPY,
      role: 'alert',
    };
  }
  const count = input.count ?? 0;
  if (count > 0) return null;
  return {
    state: 'zero',
    title: '暂无待验收',
    copy: BOT_SUPERVISE_LIST_ZERO_COPY,
    role: 'status',
  };
}


/** Detail phases. Opening detail must never imply a decision (WO-02). */
export type BotSuperviseDetailUiState =
  | 'not-wired'
  | 'loading'
  | 'ready'
  | 'unauthorized'
  | 'network'
  | 'service'
  | 'missing'
  | 'stale';

export type BotSuperviseDetailResolved = {
  state: BotSuperviseDetailUiState;
  title: string;
  copy: string;
  role: 'status' | 'alert';
  /** True only when a successful read for the selected id is applied. */
  showFields: boolean;
};

export const BOT_SUPERVISE_DETAIL_NOT_WIRED_COPY =
  '验收详情接口尚未接线。打开详情不会发送 accept/reject，也不会把 Bot ID 当作监督对象 ID。';

export const BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD = '未知／未提供';

export function resolveBotSuperviseDetailState(input: {
  wiring?: BotSuperviseListWiring;
  loading?: boolean;
  errorKind?: BotSuperviseErrorKind | null;
  errorCopy?: string | null;
  /** Selected supervise object id (NOT bot id by default). */
  selectedId?: string | null;
  /** Id that the last successful/failed payload belonged to. */
  payloadId?: string | null;
  hasPayload?: boolean;
  /** When true, keep prior fields but mark read status (A→B race / refresh fail). */
  staleRead?: boolean;
}): BotSuperviseDetailResolved {
  const wiring = input.wiring ?? BOT_SUPERVISE_LIST_WIRING;
  if (wiring === 'not-wired') {
    return {
      state: 'not-wired',
      title: '验收详情尚未接线',
      copy: BOT_SUPERVISE_DETAIL_NOT_WIRED_COPY,
      role: 'status',
      showFields: false,
    };
  }
  if (input.loading) {
    return {
      state: 'loading',
      title: '正在读取验收详情…',
      copy: '读取中。进入详情、切换对象或查看证据均不发送 accept/reject。',
      role: 'status',
      showFields: false,
    };
  }
  if (input.staleRead && input.hasPayload) {
    return {
      state: 'stale',
      title: '当前读取失败，仍显示上次内容',
      copy: input.errorCopy ?? '详情刷新失败；下方仍是上一轮成功读取，读取状态已标明失败。不会回退到另一对象或示例。',
      role: 'alert',
      showFields: true,
    };
  }
  if (input.errorKind === 'unauthorized') {
    return {
      state: 'unauthorized',
      title: '无权读取该验收对象',
      copy: input.errorCopy ?? '当前会话无权读取该监督对象。不会假装已打开详情。',
      role: 'alert',
      showFields: false,
    };
  }
  if (input.errorKind === 'missing') {
    return {
      state: 'missing',
      title: '未找到该验收对象',
      copy: input.errorCopy ?? '监督对象不存在或不可见。不是未登录，也不是读取失败冒充空详情。',
      role: 'alert',
      showFields: false,
    };
  }
  if (input.errorKind === 'network') {
    return {
      state: 'network',
      title: '网络异常',
      copy: input.errorCopy ?? '网络异常，验收详情暂时读不出来。不会回退成另一对象。',
      role: 'alert',
      showFields: false,
    };
  }
  if (input.errorKind) {
    return {
      state: 'service',
      title: '服务异常',
      copy: input.errorCopy ?? '服务异常，验收详情暂时读不出来。不会回退成另一对象。',
      role: 'alert',
      showFields: false,
    };
  }
  if (
    input.hasPayload &&
    input.selectedId &&
    input.payloadId &&
    input.selectedId === input.payloadId
  ) {
    return {
      state: 'ready',
      title: '验收详情',
      copy: '只读。任务完成与验收通过分别呈现；缺字段显示未知／未提供。打开详情不发送决定。',
      role: 'status',
      showFields: true,
    };
  }
  return {
    state: 'loading',
    title: '正在读取验收详情…',
    copy: '尚未取得与当前选中对象一致的详情。',
    role: 'status',
    showFields: false,
  };
}

/**
 * A→B race guard: only apply a settled read when generation + selected id still match.
 * Late A success/failure must not overwrite B.
 */
export function shouldApplySuperviseDetailRead(input: {
  generation: number;
  selectedId: string;
  settledGeneration: number;
  settledId: string;
}): boolean {
  return (
    input.generation === input.settledGeneration &&
    input.selectedId === input.settledId &&
    input.selectedId.length > 0
  );
}

/** Read-only field view model. Never invent accept/reject controls here. */
export type BotSuperviseDetailFields = {
  /** Supervise object identity from server — not Bot registry id by default. */
  objectId: string;
  taskStatus: string;
  taskComplete: string;
  acceptanceStatus: string;
  evidenceRef: string;
};

export function normalizeSuperviseDetailFields(
  raw: Partial<BotSuperviseDetailFields> | null | undefined,
  fallbackId: string,
): BotSuperviseDetailFields {
  const unknown = BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD;
  return {
    objectId: (raw?.objectId && String(raw.objectId).trim()) || fallbackId || unknown,
    taskStatus: (raw?.taskStatus && String(raw.taskStatus).trim()) || unknown,
    taskComplete: (raw?.taskComplete && String(raw.taskComplete).trim()) || unknown,
    acceptanceStatus: (raw?.acceptanceStatus && String(raw.acceptanceStatus).trim()) || unknown,
    evidenceRef: (raw?.evidenceRef && String(raw.evidenceRef).trim()) || unknown,
  };
}



/**
 * WO-02 / P1-F: explicit accept/reject + persistent re-read honesty.
 *
 * Extends WO-01 supervise module. Production decision wiring stays not-wired until a real
 * bot-acceptance decide API exists. Admin CLEAR: do NOT invent live GET /api/v1/bot-acceptances
 * in this slice (that knife is AFTER WO-02 and WO-03 stubs).
 *
 * Rules:
 * - Entering detail / switching object / viewing evidence NEVER sends a decision.
 * - Only an explicit Accept or Reject user action may attempt a decide request (when live).
 * - When not-wired: buttons visible but disabled; no fake persist success; no 「已验收」.
 * - Copy distinguishes not-wired vs error vs already-decided.
 * - Banned: invent Decision/G-04/payment, bot↔bot, fake success toast.
 */

/** live reserved for when decide + re-read API exist; production stays not-wired. */
export type BotSuperviseDecisionWiring = 'not-wired' | 'live';

export const BOT_SUPERVISE_DECISION_WIRING: BotSuperviseDecisionWiring = 'not-wired';

export type BotSuperviseDecisionAction = 'accept' | 'reject';

/**
 * Decision control / outcome phases for detail UI.
 * not-wired is NEVER shown as accepted/rejected success.
 */
export type BotSuperviseDecisionUiState =
  | 'not-wired'
  | 'idle'
  | 'submitting'
  | 'accepted'
  | 'rejected'
  | 'already-decided'
  | 'unauthorized'
  | 'network'
  | 'service'
  | 'conflict'
  | 'identity-mismatch';

export type BotSuperviseDecisionControls = {
  state: BotSuperviseDecisionUiState;
  /** Buttons are rendered when true (WO-02 requires explicit Accept/Reject visible). */
  showActions: boolean;
  acceptEnabled: boolean;
  rejectEnabled: boolean;
  acceptLabel: string;
  rejectLabel: string;
  statusTitle: string;
  statusCopy: string;
  role: 'status' | 'alert';
  /** True only when a contract-confirmed decide success may show 「已验收」/「已拒绝」. */
  mayShowPersistedSuccess: boolean;
};

export const BOT_SUPERVISE_DECISION_NOT_WIRED_COPY =
  '验收决定接口尚未接线。Accept/Reject 按钮可见但不可用；不会假装已提交或已验收。进入详情不会发送决定。';

export const BOT_SUPERVISE_DECISION_ALREADY_COPY =
  '该对象已有权威决定结果。不会重复提交，也不会把进入详情当成新决定。';

export const BOT_SUPERVISE_DECISION_ACCEPTED_COPY =
  '服务端已确认验收通过，并已回读同一对象的决定状态。';

export const BOT_SUPERVISE_DECISION_REJECTED_COPY =
  '服务端已确认验收拒绝，并已回读同一对象的决定状态。';

export const BOT_SUPERVISE_DECISION_UNAUTHORIZED_COPY =
  '当前会话无权提交验收决定（或未登录）。不会假装已验收。';

export const BOT_SUPERVISE_DECISION_NETWORK_COPY =
  '网络异常，决定请求未得到确认。不会显示「已验收」。';

export const BOT_SUPERVISE_DECISION_SERVICE_COPY =
  '服务异常，决定请求未得到确认。不会显示「已验收」。';

export const BOT_SUPERVISE_DECISION_CONFLICT_COPY =
  '版本或状态冲突，决定未被接受。不会显示「已验收」。';

export const BOT_SUPERVISE_DECISION_IDENTITY_COPY =
  '回执对象与本次目标不一致（合同错误）。不会显示「已验收」。';

/**
 * Gate: only when wiring is live AND the caller supplies an explicit user action
 * may a decide request be sent. Navigate/open/refresh never passes an action.
 */
export function shouldSendSuperviseDecision(input: {
  wiring?: BotSuperviseDecisionWiring;
  /** Must be set only from an explicit Accept/Reject click handler. */
  explicitAction?: BotSuperviseDecisionAction | null;
  /** When true, object already has a terminal decision — do not re-send. */
  alreadyDecided?: boolean;
}): boolean {
  const wiring = input.wiring ?? BOT_SUPERVISE_DECISION_WIRING;
  if (wiring !== 'live') return false;
  if (input.alreadyDecided) return false;
  return input.explicitAction === 'accept' || input.explicitAction === 'reject';
}

/**
 * Entering / selecting detail never constitutes a decide intent.
 * Used by shells and tests: navigate ≠ decide.
 */
export function superviseDetailEnterImpliesDecision(): false {
  return false;
}

/**
 * Resolve Accept/Reject control visibility and enabled state.
 * not-wired: show disabled buttons + honest copy (no fake success).
 */
export function resolveBotSuperviseDecisionControls(input: {
  wiring?: BotSuperviseDecisionWiring;
  /** Detail list/detail read wiring — if not-wired, decide stays not-wired too. */
  listWiring?: BotSuperviseListWiring;
  submitting?: boolean;
  alreadyDecided?: boolean;
  decidedAs?: 'accepted' | 'rejected' | null;
  errorKind?: BotSuperviseErrorKind | null;
  errorCopy?: string | null;
  /** After a confirmed live success + re-read match. */
  persistedSuccess?: 'accepted' | 'rejected' | null;
}): BotSuperviseDecisionControls {
  const wiring = input.wiring ?? BOT_SUPERVISE_DECISION_WIRING;
  const listWiring = input.listWiring ?? BOT_SUPERVISE_LIST_WIRING;

  // Production / stub path: never enable, never claim persisted success.
  if (wiring === 'not-wired' || listWiring === 'not-wired') {
    return {
      state: 'not-wired',
      showActions: true,
      acceptEnabled: false,
      rejectEnabled: false,
      acceptLabel: 'Accept（未接线）',
      rejectLabel: 'Reject（未接线）',
      statusTitle: '验收决定尚未接线',
      statusCopy: BOT_SUPERVISE_DECISION_NOT_WIRED_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
    };
  }

  if (input.submitting) {
    return {
      state: 'submitting',
      showActions: true,
      acceptEnabled: false,
      rejectEnabled: false,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '正在提交决定…',
      statusCopy: '已发出显式决定请求，等待真实回执。在确认前不会显示「已验收」。',
      role: 'status',
      mayShowPersistedSuccess: false,
    };
  }

  if (input.persistedSuccess === 'accepted') {
    return {
      state: 'accepted',
      showActions: true,
      acceptEnabled: false,
      rejectEnabled: false,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '已验收',
      statusCopy: BOT_SUPERVISE_DECISION_ACCEPTED_COPY,
      role: 'status',
      mayShowPersistedSuccess: true,
    };
  }

  if (input.persistedSuccess === 'rejected') {
    return {
      state: 'rejected',
      showActions: true,
      acceptEnabled: false,
      rejectEnabled: false,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '已拒绝',
      statusCopy: BOT_SUPERVISE_DECISION_REJECTED_COPY,
      role: 'status',
      mayShowPersistedSuccess: true,
    };
  }

  if (input.alreadyDecided || input.decidedAs) {
    return {
      state: 'already-decided',
      showActions: true,
      acceptEnabled: false,
      rejectEnabled: false,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '已有决定',
      statusCopy: input.errorCopy ?? BOT_SUPERVISE_DECISION_ALREADY_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
    };
  }

  if (input.errorKind === 'unauthorized') {
    return {
      state: 'unauthorized',
      showActions: true,
      acceptEnabled: false,
      rejectEnabled: false,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '无权提交决定',
      statusCopy: input.errorCopy ?? BOT_SUPERVISE_DECISION_UNAUTHORIZED_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
    };
  }

  if (input.errorKind === 'network') {
    return {
      state: 'network',
      showActions: true,
      acceptEnabled: true,
      rejectEnabled: true,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '网络异常',
      statusCopy: input.errorCopy ?? BOT_SUPERVISE_DECISION_NETWORK_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
    };
  }

  if (input.errorKind === 'other' || input.errorKind === 'service' || input.errorKind === 'missing') {
    // 'conflict' and identity use errorCopy override via dedicated helpers below when live.
    const isConflict = input.errorCopy === BOT_SUPERVISE_DECISION_CONFLICT_COPY;
    const isIdentity = input.errorCopy === BOT_SUPERVISE_DECISION_IDENTITY_COPY;
    if (isConflict) {
      return {
        state: 'conflict',
        showActions: true,
        acceptEnabled: true,
        rejectEnabled: true,
        acceptLabel: 'Accept',
        rejectLabel: 'Reject',
        statusTitle: '状态冲突',
        statusCopy: BOT_SUPERVISE_DECISION_CONFLICT_COPY,
        role: 'alert',
        mayShowPersistedSuccess: false,
      };
    }
    if (isIdentity) {
      return {
        state: 'identity-mismatch',
        showActions: true,
        acceptEnabled: false,
        rejectEnabled: false,
        acceptLabel: 'Accept',
        rejectLabel: 'Reject',
        statusTitle: '回执身份不符',
        statusCopy: BOT_SUPERVISE_DECISION_IDENTITY_COPY,
        role: 'alert',
        mayShowPersistedSuccess: false,
      };
    }
    return {
      state: 'service',
      showActions: true,
      acceptEnabled: true,
      rejectEnabled: true,
      acceptLabel: 'Accept',
      rejectLabel: 'Reject',
      statusTitle: '服务异常',
      statusCopy: input.errorCopy ?? BOT_SUPERVISE_DECISION_SERVICE_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
    };
  }

  return {
    state: 'idle',
    showActions: true,
    acceptEnabled: true,
    rejectEnabled: true,
    acceptLabel: 'Accept',
    rejectLabel: 'Reject',
    statusTitle: '待显式决定',
    statusCopy: '仅点击 Accept 或 Reject 才会发送决定。进入详情、切换对象或查看证据不会发送。',
    role: 'status',
    mayShowPersistedSuccess: false,
  };
}

/**
 * After a live submit: only contract-confirmed success + matching object id may claim persisted.
 * "请求已受理" alone must NOT become 「已验收」.
 */
export function resolvePersistedDecisionSuccess(input: {
  wiring?: BotSuperviseDecisionWiring;
  requestAcceptedOnly?: boolean;
  contractConfirmed?: boolean;
  targetId: string;
  receiptId?: string | null;
  action?: BotSuperviseDecisionAction | null;
  reReadStatus?: 'accepted' | 'rejected' | 'pending' | 'error' | null;
}): 'accepted' | 'rejected' | null {
  const wiring = input.wiring ?? BOT_SUPERVISE_DECISION_WIRING;
  if (wiring !== 'live') return null;
  if (input.requestAcceptedOnly && !input.contractConfirmed) return null;
  if (!input.contractConfirmed) return null;
  if (!input.receiptId || input.receiptId !== input.targetId) return null;
  if (input.reReadStatus === 'accepted' && input.action === 'accept') return 'accepted';
  if (input.reReadStatus === 'rejected' && input.action === 'reject') return 'rejected';
  return null;
}


