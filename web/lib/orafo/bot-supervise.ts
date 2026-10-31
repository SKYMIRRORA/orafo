/**
 * WO-01 / P1-F: read-only supervise (pending-acceptance) list + acceptance detail honesty.
 *
 * Desk evidence (Bot WT tip 5013f5a6a, 2026-10-31 Asia/Singapore):
 * - Bots registry EXISTS: GET/POST /bots, GET/PATCH /bots/:id (creator-private registry only).
 * - No pending-acceptance / supervise-object list or detail endpoint, OpenAPI path, or store.
 * - Bot id MUST NOT be treated as supervise/acceptance object id by default (A19 WO-01 AC3).
 * Decision: wiring = not-wired (BLOCKED for live close). Never invent Decision/accept/reject,
 * never GET /bots as a stand-in for 待验收, never fake zero-records as listed success.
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
