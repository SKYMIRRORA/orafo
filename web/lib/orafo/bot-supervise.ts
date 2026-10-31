/**
 * WO-01 / P1-F: read-only supervise (pending-acceptance) list + acceptance detail honesty.
 * WO-02 / P1-F: explicit Accept/Reject + persistent re-read honesty (appended below).
 * WO-03 / P1-F: lost-response recovery by original operation identity (appended below).
 *
 * Desk evidence (Bot WT tip after live bot-acceptances API, 2026-10-31 Asia/Singapore):
 * - Bots registry EXISTS: GET/POST /bots, GET/PATCH /bots/:id (creator-private).
 * - Live bot-acceptances EXISTS: GET /bot-acceptances?status=pending, GET /:id,
 *   POST /:id/accept, POST /:id/reject (optional reason). Creator-private; empty≠error; 401≠403.
 * - Bot id MUST NOT be treated as supervise/acceptance object id by default (A19 WO-01 AC3).
 * Decision: list + decision + outcome-query wiring = live (honest consume). Never invent
 * Decision/G-04/payment, never GET /bots as a stand-in for 待验收, never fake zero-records
 * or fake 「已验收」, never auto-replay write as lost-response recovery.
 */

/** live against GET /bot-acceptances?status=pending (+ detail GET). */
export type BotSuperviseListWiring = 'not-wired' | 'live';

export const BOT_SUPERVISE_LIST_WIRING: BotSuperviseListWiring = 'live';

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
 * Extends WO-01 supervise module. Production decision wiring is live against
 * POST /bot-acceptances/:id/accept|reject (creator-private). Shells must still gate on
 * explicit Accept/Reject; enter-detail never decides; no Decision/G-04 invent.
 *
 * Rules:
 * - Entering detail / switching object / viewing evidence NEVER sends a decision.
 * - Only an explicit Accept or Reject user action may attempt a decide request (when live).
 * - When not-wired: buttons visible but disabled; no fake persist success; no 「已验收」.
 * - Copy distinguishes not-wired vs error vs already-decided.
 * - Banned: invent Decision/G-04/payment, bot↔bot, fake success toast.
 */

/** live against POST /bot-acceptances/:id/accept|reject + GET re-read. */
export type BotSuperviseDecisionWiring = 'not-wired' | 'live';

export const BOT_SUPERVISE_DECISION_WIRING: BotSuperviseDecisionWiring = 'live';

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


/**
 * WO-03 / P1-F: after lost response, query result by original operation identity.
 *
 * Extends WO-02 decide honesty. When an accept/reject response is lost (network drop /
 * unknown outcome), recover by querying with the **original** operation identity
 * (acceptance id + intended action) — never by guessing from UI alone, never by
 * inventing a new operation id, never by auto-replaying the write.
 *
 * Production outcome-query wiring is live against GET /bot-acceptances/:id
 * (original-operation receipt re-read). Recovery stays READ-only; never auto-replay writes.
 *
 * Rules:
 * - Preserve identity before / at send time; refresh must still find that identity.
 * - Unknown / lost response → 「结果待核对」/「结果未确认，可按原操作查询」; never infer success/fail.
 * - 「核对原操作」/ refresh = contract READ only; shouldReplaySuperviseDecisionAsRecovery is always false.
 * - Not-found / query-fail / still-processing ≠ "original op did not execute" and ≠ fake success.
 * - Apply recovered result only when receipt id matches the preserved identity + current selection.
 * - If no query contract: record 「原回执查询合同未满足」; never use a second write as recovery.
 * - Banned: invent Decision/G-04/payment, bot↔bot, fake confirmed accepted/rejected.
 */

/** live against GET /bot-acceptances/:id by preserved original operation identity. */
export type BotSuperviseOutcomeQueryWiring = 'not-wired' | 'live';

export const BOT_SUPERVISE_OUTCOME_QUERY_WIRING: BotSuperviseOutcomeQueryWiring = 'live';

/**
 * Original operation identity for decide recovery (A17-09 / WO-03).
 * acceptanceId is the supervise/acceptance object id — NOT bot registry id by default.
 */
export type BotSuperviseOperationIdentity = {
  acceptanceId: string;
  intendedAction: BotSuperviseDecisionAction;
  /** Optional correlation id when a later contract supplies one; never invent here. */
  clientRequestId?: string | null;
};

export type BotSuperviseOutcomeUiState =
  | 'not-wired'
  | 'idle'
  | 'outcome-unconfirmed'
  | 'querying'
  | 'query-failed'
  | 'not-found-yet'
  | 'still-processing'
  | 'confirmed-accepted'
  | 'confirmed-rejected'
  | 'contract-unmet'
  | 'unauthorized'
  | 'identity-mismatch';

export type BotSuperviseOutcomeQueryControls = {
  state: BotSuperviseOutcomeUiState;
  /** 「核对原操作」 control is rendered when true. */
  showQueryAction: boolean;
  queryEnabled: boolean;
  queryLabel: string;
  statusTitle: string;
  statusCopy: string;
  role: 'status' | 'alert';
  /** True only when a contract-confirmed recovery may show 「已验收」/「已拒绝」. */
  mayShowPersistedSuccess: boolean;
  /** Preserved identity echoed for UI/tests; null when none. */
  identity: BotSuperviseOperationIdentity | null;
};

export const BOT_SUPERVISE_OUTCOME_NOT_WIRED_COPY =
  '原回执查询合同未满足（尚未接线）。丢响应后不能以再次写请求充当恢复；结果未确认时不会假装已验收或已拒绝。';

export const BOT_SUPERVISE_OUTCOME_UNCONFIRMED_COPY =
  '结果未确认，可按原操作查询。服务端可能已处理但响应丢失；不会推断成功或失败，也不会自动重放 accept/reject。';

export const BOT_SUPERVISE_OUTCOME_QUERYING_COPY =
  '正在按原操作身份读取回执。这是只读核对，不会重放 accept/reject，也不会另造操作 ID。';

export const BOT_SUPERVISE_OUTCOME_QUERY_FAILED_COPY =
  '原操作回执查询失败。不能据此判定原操作未执行，也不会显示「已验收」。';

export const BOT_SUPERVISE_OUTCOME_NOT_FOUND_COPY =
  '暂未查到原操作回执。不能据此判定原操作未执行或已失败，也不会显示「已验收」。';

export const BOT_SUPERVISE_OUTCOME_STILL_PROCESSING_COPY =
  '原操作仍处理中。结果待核对；不会推断成功或失败，也不会自动重放写请求。';

export const BOT_SUPERVISE_OUTCOME_CONTRACT_UNMET_COPY =
  '原回执查询合同未满足。不能以再次写请求充当恢复，也不会假装已核对成功。';

export const BOT_SUPERVISE_OUTCOME_UNAUTHORIZED_COPY =
  '当前会话无权查询原操作回执（或未登录）。不会假装已核对或已验收。';

export const BOT_SUPERVISE_OUTCOME_IDENTITY_COPY =
  '恢复回执与原操作身份或当前选中对象不一致。不会把结果写入另一个对象，也不会显示「已验收」。';

export const BOT_SUPERVISE_OUTCOME_CONFIRMED_ACCEPTED_COPY =
  '已按原操作身份读回权威验收通过结果，并与同一对象回执对齐。';

export const BOT_SUPERVISE_OUTCOME_CONFIRMED_REJECTED_COPY =
  '已按原操作身份读回权威验收拒绝结果，并与同一对象回执对齐。';

/**
 * Build / preserve the original operation identity before a decide send.
 * Returns null when acceptanceId or action is missing — never invents ids.
 */
export function buildSuperviseOperationIdentity(input: {
  acceptanceId?: string | null;
  intendedAction?: BotSuperviseDecisionAction | null;
  clientRequestId?: string | null;
}): BotSuperviseOperationIdentity | null {
  const acceptanceId = (input.acceptanceId && String(input.acceptanceId).trim()) || '';
  if (!acceptanceId) return null;
  if (input.intendedAction !== 'accept' && input.intendedAction !== 'reject') return null;
  const identity: BotSuperviseOperationIdentity = {
    acceptanceId,
    intendedAction: input.intendedAction,
  };
  if (input.clientRequestId != null && String(input.clientRequestId).trim()) {
    identity.clientRequestId = String(input.clientRequestId).trim();
  }
  return identity;
}

/**
 * True when a decide attempt has an unknown / lost response and must not invent success.
 * UI-only guesses (button pressed, optimistic toast) are NOT confirmation.
 */
export function isSuperviseOutcomeUnconfirmed(input: {
  /** Decide was attempted (explicit action sent or would-be send under live). */
  decideAttempted?: boolean;
  /** Transport / client lost the response or never got a parseable outcome. */
  responseLostOrUnknown?: boolean;
  /** Authoritative confirmed outcome already applied. */
  confirmedOutcome?: 'accepted' | 'rejected' | null;
}): boolean {
  if (input.confirmedOutcome === 'accepted' || input.confirmedOutcome === 'rejected') {
    return false;
  }
  return Boolean(input.decideAttempted && input.responseLostOrUnknown);
}

/**
 * Gate: only when outcome-query wiring is live AND an explicit query intent is supplied
 * AND a preserved original identity exists may a READ recovery query be sent.
 * Navigate / open / refresh-without-identity never queries; never invents identity.
 */
export function shouldQuerySuperviseOutcomeByIdentity(input: {
  wiring?: BotSuperviseOutcomeQueryWiring;
  identity?: BotSuperviseOperationIdentity | null;
  /** Must be set only from explicit 「核对原操作」 or recovery-refresh that carries identity. */
  explicitQuery?: boolean;
}): boolean {
  const wiring = input.wiring ?? BOT_SUPERVISE_OUTCOME_QUERY_WIRING;
  if (wiring !== 'live') return false;
  if (!input.explicitQuery) return false;
  const id = input.identity;
  if (!id || !id.acceptanceId) return false;
  if (id.intendedAction !== 'accept' && id.intendedAction !== 'reject') return false;
  return true;
}

/**
 * Recovery must NEVER auto-replay accept/reject writes (WO-03 AC3 / AC8).
 * Always false — kept as a named gate for shells and tests.
 */
export function shouldReplaySuperviseDecisionAsRecovery(_input?: {
  wiring?: BotSuperviseOutcomeQueryWiring;
  identity?: BotSuperviseOperationIdentity | null;
  responseLostOrUnknown?: boolean;
}): false {
  return false;
}

/**
 * Apply a recovered authoritative outcome only when receipt matches the preserved
 * operation identity AND the current selected supervise object (WO-03 AC5 / AC6).
 */
export function shouldApplyRecoveredSuperviseOutcome(input: {
  identity: BotSuperviseOperationIdentity | null | undefined;
  currentSelectedId?: string | null;
  receiptId?: string | null;
}): boolean {
  if (!input.identity || !input.identity.acceptanceId) return false;
  const selected = (input.currentSelectedId && String(input.currentSelectedId).trim()) || '';
  const receipt = (input.receiptId && String(input.receiptId).trim()) || '';
  if (!selected || !receipt) return false;
  return (
    input.identity.acceptanceId === selected &&
    input.identity.acceptanceId === receipt
  );
}

/**
 * Map a live recovery read to persisted success. not-wired / unconfirmed / mismatch → null.
 * Aligns with resolvePersistedDecisionSuccess: no fake confirmed accepted/rejected.
 */
export function resolveRecoveredOutcomeSuccess(input: {
  wiring?: BotSuperviseOutcomeQueryWiring;
  identity?: BotSuperviseOperationIdentity | null;
  currentSelectedId?: string | null;
  receiptId?: string | null;
  /** Authoritative status from receipt query — not UI guess. */
  receiptStatus?: 'accepted' | 'rejected' | 'pending' | 'error' | 'missing' | null;
  contractConfirmed?: boolean;
}): 'accepted' | 'rejected' | null {
  const wiring = input.wiring ?? BOT_SUPERVISE_OUTCOME_QUERY_WIRING;
  if (wiring !== 'live') return null;
  if (!input.contractConfirmed) return null;
  if (
    !shouldApplyRecoveredSuperviseOutcome({
      identity: input.identity,
      currentSelectedId: input.currentSelectedId,
      receiptId: input.receiptId,
    })
  ) {
    return null;
  }
  const action = input.identity?.intendedAction;
  if (input.receiptStatus === 'accepted' && action === 'accept') return 'accepted';
  if (input.receiptStatus === 'rejected' && action === 'reject') return 'rejected';
  return null;
}

/**
 * Resolve lost-response / outcome-query UI.
 * not-wired: show disabled 「核对原操作」 + honest contract-unmet copy; never fake success.
 */
export function resolveSuperviseOutcomeQueryControls(input: {
  wiring?: BotSuperviseOutcomeQueryWiring;
  /** Decision wiring — if not-wired, outcome query stays not-wired too. */
  decisionWiring?: BotSuperviseDecisionWiring;
  listWiring?: BotSuperviseListWiring;
  identity?: BotSuperviseOperationIdentity | null;
  outcomeUnconfirmed?: boolean;
  querying?: boolean;
  queryErrorKind?: BotSuperviseErrorKind | null;
  queryErrorCopy?: string | null;
  /** Live query saw no receipt yet. */
  notFoundYet?: boolean;
  stillProcessing?: boolean;
  /** After contract-confirmed recovery match. */
  recoveredSuccess?: 'accepted' | 'rejected' | null;
  /** Explicit: existing interfaces cannot query original result. */
  contractUnmet?: boolean;
}): BotSuperviseOutcomeQueryControls {
  const wiring = input.wiring ?? BOT_SUPERVISE_OUTCOME_QUERY_WIRING;
  const decisionWiring = input.decisionWiring ?? BOT_SUPERVISE_DECISION_WIRING;
  const listWiring = input.listWiring ?? BOT_SUPERVISE_LIST_WIRING;
  const identity = input.identity ?? null;

  if (
    wiring === 'not-wired' ||
    decisionWiring === 'not-wired' ||
    listWiring === 'not-wired' ||
    input.contractUnmet
  ) {
    const unmetLive = Boolean(input.contractUnmet && wiring === 'live');
    return {
      state: unmetLive ? 'contract-unmet' : 'not-wired',
      showQueryAction: true,
      queryEnabled: false,
      queryLabel: '核对原操作（未接线）',
      statusTitle: unmetLive ? '原回执查询合同未满足' : '原回执查询尚未接线',
      statusCopy: unmetLive
        ? BOT_SUPERVISE_OUTCOME_CONTRACT_UNMET_COPY
        : BOT_SUPERVISE_OUTCOME_NOT_WIRED_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.recoveredSuccess === 'accepted') {
    return {
      state: 'confirmed-accepted',
      showQueryAction: true,
      queryEnabled: false,
      queryLabel: '核对原操作',
      statusTitle: '已验收',
      statusCopy: BOT_SUPERVISE_OUTCOME_CONFIRMED_ACCEPTED_COPY,
      role: 'status',
      mayShowPersistedSuccess: true,
      identity,
    };
  }

  if (input.recoveredSuccess === 'rejected') {
    return {
      state: 'confirmed-rejected',
      showQueryAction: true,
      queryEnabled: false,
      queryLabel: '核对原操作',
      statusTitle: '已拒绝',
      statusCopy: BOT_SUPERVISE_OUTCOME_CONFIRMED_REJECTED_COPY,
      role: 'status',
      mayShowPersistedSuccess: true,
      identity,
    };
  }

  if (input.querying) {
    return {
      state: 'querying',
      showQueryAction: true,
      queryEnabled: false,
      queryLabel: '核对原操作',
      statusTitle: '正在核对原操作…',
      statusCopy: BOT_SUPERVISE_OUTCOME_QUERYING_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.queryErrorKind === 'unauthorized') {
    return {
      state: 'unauthorized',
      showQueryAction: true,
      queryEnabled: false,
      queryLabel: '核对原操作',
      statusTitle: '无权查询原操作',
      statusCopy: input.queryErrorCopy ?? BOT_SUPERVISE_OUTCOME_UNAUTHORIZED_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.queryErrorKind === 'other' && input.queryErrorCopy === BOT_SUPERVISE_OUTCOME_IDENTITY_COPY) {
    return {
      state: 'identity-mismatch',
      showQueryAction: true,
      queryEnabled: Boolean(identity),
      queryLabel: '核对原操作',
      statusTitle: '回执身份不符',
      statusCopy: BOT_SUPERVISE_OUTCOME_IDENTITY_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.queryErrorKind) {
    return {
      state: 'query-failed',
      showQueryAction: true,
      queryEnabled: Boolean(identity),
      queryLabel: '核对原操作',
      statusTitle: '原操作查询失败',
      statusCopy: input.queryErrorCopy ?? BOT_SUPERVISE_OUTCOME_QUERY_FAILED_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.stillProcessing) {
    return {
      state: 'still-processing',
      showQueryAction: true,
      queryEnabled: Boolean(identity),
      queryLabel: '核对原操作',
      statusTitle: '结果待核对',
      statusCopy: BOT_SUPERVISE_OUTCOME_STILL_PROCESSING_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.notFoundYet) {
    return {
      state: 'not-found-yet',
      showQueryAction: true,
      queryEnabled: Boolean(identity),
      queryLabel: '核对原操作',
      statusTitle: '结果待核对',
      statusCopy: BOT_SUPERVISE_OUTCOME_NOT_FOUND_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  if (input.outcomeUnconfirmed) {
    return {
      state: 'outcome-unconfirmed',
      showQueryAction: true,
      queryEnabled: Boolean(identity),
      queryLabel: '核对原操作',
      statusTitle: '结果待核对',
      statusCopy: BOT_SUPERVISE_OUTCOME_UNCONFIRMED_COPY,
      role: 'alert',
      mayShowPersistedSuccess: false,
      identity,
    };
  }

  return {
    state: 'idle',
    showQueryAction: true,
    queryEnabled: Boolean(identity),
    queryLabel: '核对原操作',
    statusTitle: '可按原操作查询',
    statusCopy:
      '若决定响应丢失或结果未确认，请按原操作身份（验收对象 ID + 意图动作）只读核对；不会自动重放写请求。',
    role: 'status',
    mayShowPersistedSuccess: false,
    identity,
  };
}

/**
 * Enqueue / create entry for pending acceptances (「pending 从哪来」).
 *
 * Desk inventory (Bot WT tip cab268cae / live API cbd352245, 2026-10-31 Asia/Singapore):
 * - Mig 164: "No public create in v1 (producers/tests insert)".
 * - OpenAPI `/bot-acceptances` = GET only; no POST create/enqueue.
 * - HTTP: GET list, GET/:id, POST /:id/accept|reject only.
 * - `InsertBotAcceptance` exists as **internal/test seed** only — not an HTTP contract.
 * Decision: wiring = not-wired. Honest entry UI on supervise shell; never fake POST success;
 * never invent Decision/G-04; never treat bots create as acceptance enqueue.
 * Admin previously shipped list+decide; STUB entry is correct until a public create contract.
 */

/** not-wired until a public POST /bot-acceptances (or named enqueue) exists. */
export type BotSuperviseEnqueueWiring = 'not-wired' | 'live';

/** Production stays not-wired: no public create/enqueue OpenAPI path. */
export const BOT_SUPERVISE_ENQUEUE_WIRING: BotSuperviseEnqueueWiring = 'not-wired';

export type BotSuperviseEnqueueUiState = 'not-wired' | 'idle' | 'submitting' | 'unauthorized' | 'error';

export type BotSuperviseEnqueueControls = {
  state: BotSuperviseEnqueueUiState;
  /** Entry control rendered when true (visible honesty even when disabled). */
  showEntry: boolean;
  entryEnabled: boolean;
  entryLabel: string;
  statusTitle: string;
  statusCopy: string;
  role: 'status' | 'alert';
  /** Never true while not-wired — bans fake 「已入队」. */
  mayShowPersistedSuccess: boolean;
};

export const BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY =
  '暂无入队合同：公开创建／入队接口尚未接线（mig 164 / OpenAPI 仅 list+decide；pending 目前仅内部／测试 Insert）。不会假装已入队或已创建。';

export const BOT_SUPERVISE_ENQUEUE_NOT_WIRED_TITLE = '验收入队尚未接线';

/**
 * Gate: only live wiring + explicit user enqueue action may POST.
 * Navigate / open supervise / fill draft never enqueue.
 */
export function shouldSendSuperviseEnqueue(input: {
  wiring?: BotSuperviseEnqueueWiring;
  explicitEnqueue?: boolean;
  inFlight?: boolean;
}): boolean {
  const wiring = input.wiring ?? BOT_SUPERVISE_ENQUEUE_WIRING;
  if (wiring !== 'live') return false;
  if (input.inFlight) return false;
  return Boolean(input.explicitEnqueue);
}

/**
 * Resolve enqueue entry controls for supervise shell.
 * not-wired: visible disabled entry + 「暂无入队合同」; no fake persist.
 */
export function resolveBotSuperviseEnqueueControls(input?: {
  wiring?: BotSuperviseEnqueueWiring;
  submitting?: boolean;
  errorKind?: BotSuperviseErrorKind | null;
  errorCopy?: string | null;
}): BotSuperviseEnqueueControls {
  const wiring = input?.wiring ?? BOT_SUPERVISE_ENQUEUE_WIRING;
  if (wiring === 'not-wired') {
    return {
      state: 'not-wired',
      showEntry: true,
      entryEnabled: false,
      entryLabel: '入队（未接线）',
      statusTitle: BOT_SUPERVISE_ENQUEUE_NOT_WIRED_TITLE,
      statusCopy: BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY,
      role: 'status',
      mayShowPersistedSuccess: false,
    };
  }
  if (input?.submitting) {
    return {
      state: 'submitting',
      showEntry: true,
      entryEnabled: false,
      entryLabel: '入队',
      statusTitle: '正在入队…',
      statusCopy: '已发出显式入队请求，等待真实回执。确认前不会显示「已入队」。',
      role: 'status',
      mayShowPersistedSuccess: false,
    };
  }
  if (input?.errorKind === 'unauthorized') {
    return {
      state: 'unauthorized',
      showEntry: true,
      entryEnabled: false,
      entryLabel: '入队',
      statusTitle: '无权入队',
      statusCopy: input.errorCopy ?? '当前会话无权入队（或未登录）。401≠403；不会假装已入队。',
      role: 'alert',
      mayShowPersistedSuccess: false,
    };
  }
  if (input?.errorKind) {
    return {
      state: 'error',
      showEntry: true,
      entryEnabled: true,
      entryLabel: '入队',
      statusTitle: '入队失败',
      statusCopy: input.errorCopy ?? '入队请求未得到确认。不会显示「已入队」。',
      role: 'alert',
      mayShowPersistedSuccess: false,
    };
  }
  return {
    state: 'idle',
    showEntry: true,
    entryEnabled: true,
    entryLabel: '入队',
    statusTitle: '可入队',
    statusCopy: '仅显式点击入队才会发送创建请求。打开监督页不会入队。',
    role: 'status',
    mayShowPersistedSuccess: false,
  };
}
