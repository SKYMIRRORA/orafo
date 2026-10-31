/**
 * A20-N02 — Agent 配置 / Studio 范围 → 首次请求身份贯通（thin honesty）。
 *
 * 身份字段沿用现有合同（勿另造）：
 * - PersonalRuntimeScope: projectId / branchId? / targetObjectId?
 * - personalAgent.profileRevision（配置版本）
 * - conversationId? / memberPersonaId?（成员对话绑定时）
 *
 * 规则：
 * - 配置/范围选择锁定身份；首次显式请求必须携带同一身份
 * - identity_mismatch / unordered / duplicate / missing 明确阻断（不静默接受）
 * - 空/缺身份 ≠ 静默默认发明
 * - 配置锁定 ≠ 执行授权（executionAuthorized 恒为 false；派发仍走既有 beforeSend/send）
 * - 阻断时保留草稿；原请求恢复不生成替代身份
 */
import type { PersonalRuntimeScope } from './personal-agent-runtime';

export const SCOPE_IDENTITY_DATA_ATTR = 'data-scope-identity-kind' as const;

export type ScopeIdentityErrorKind =
  | 'identity_mismatch'
  | 'unordered'
  | 'duplicate'
  | 'missing';

export type ScopeIdentityKind = ScopeIdentityErrorKind | 'ok';

/** 自由讨论是显式身份，不是缺省发明项目。 */
export type ScopeIdentity =
  | {
      binding: 'project';
      projectId: string;
      branchId?: string;
      targetObjectId?: string;
      profileRevision: number;
      conversationId?: string | null;
      memberPersonaId?: string;
    }
  | {
      binding: 'workspace';
      profileRevision: number;
      conversationId?: string | null;
      memberPersonaId?: string;
    };

export type ScopeIdentityLockState = {
  identity: ScopeIdentity;
  lockNonce: string;
  lockedAt: string;
  /** 首次请求已发出但回执未确认 */
  pendingNonce: string | null;
  /** 首次请求已确认接受；重放同 nonce → duplicate */
  committedNonce: string | null;
};

export type ScopeIdentityGate = {
  kind: ScopeIdentityKind;
  allowSend: boolean;
  /** 配置锁定从不授予执行权 */
  executionAuthorized: false;
  draftPreserved: true;
  message: string;
  dataAttr: typeof SCOPE_IDENTITY_DATA_ATTR;
  dataKind: ScopeIdentityKind;
  lock: ScopeIdentityLockState | null;
};

export type ScopeIdentityInput = {
  scope?: PersonalRuntimeScope | null;
  /** 必须显式传入（含 0）；缺省/NaN → missing，不发明 */
  profileRevision: number | null | undefined;
  conversationId?: string | null;
  memberPersonaId?: string;
};

function messageFor(kind: ScopeIdentityErrorKind): string {
  switch (kind) {
    case 'identity_mismatch':
      return '本次请求的范围或配置版本与已锁定身份不一致；已保留草稿，请重新选择范围后再发送。';
    case 'unordered':
      return '范围尚未锁定或请求顺序无效；已保留草稿，请先确认本次范围后再发送。';
    case 'duplicate':
      return '首次请求已发出或已接受，不能重复开跑；已保留草稿，请查看原回执。';
    case 'missing':
      return '范围或配置版本身份不完整，不会静默 invent；已保留草稿，请明确选择后再发送。';
  }
}

function gate(
  kind: ScopeIdentityKind,
  lock: ScopeIdentityLockState | null,
  allowSend: boolean,
  customMessage?: string,
): ScopeIdentityGate {
  const errorKind = kind === 'ok' ? null : kind;
  return {
    kind,
    allowSend,
    executionAuthorized: false,
    draftPreserved: true,
    message: kind === 'ok' ? '' : customMessage ?? messageFor(errorKind!),
    dataAttr: SCOPE_IDENTITY_DATA_ATTR,
    dataKind: kind,
    lock,
  };
}

function isSafeRevision(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function cleanId(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

/** 从选择/请求构造身份；缺字段 → missing（不静默补项目或版本）。 */
export function buildScopeIdentity(
  input: ScopeIdentityInput,
): { ok: true; identity: ScopeIdentity } | { ok: false; kind: 'missing'; message: string } {
  if (!isSafeRevision(input.profileRevision)) {
    return { ok: false, kind: 'missing', message: messageFor('missing') };
  }
  const projectId = cleanId(input.scope?.projectId);
  const branchId = cleanId(input.scope?.branchId);
  const targetObjectId = cleanId(input.scope?.targetObjectId);
  const conversationId =
    input.conversationId === undefined
      ? undefined
      : input.conversationId === null
        ? null
        : cleanId(input.conversationId) ?? null;
  const memberPersonaId = cleanId(input.memberPersonaId);

  if (input.scope && input.scope.projectId !== undefined && input.scope.projectId !== null && !projectId) {
    return { ok: false, kind: 'missing', message: messageFor('missing') };
  }

  if (projectId) {
    const identity: ScopeIdentity = {
      binding: 'project',
      projectId,
      profileRevision: input.profileRevision,
      ...(branchId ? { branchId } : {}),
      ...(targetObjectId ? { targetObjectId } : {}),
      ...(conversationId !== undefined ? { conversationId } : {}),
      ...(memberPersonaId ? { memberPersonaId } : {}),
    };
    return { ok: true, identity };
  }

  // 无 scope / 空选择 → 显式 workspace（自由讨论），不是 invent 项目
  const identity: ScopeIdentity = {
    binding: 'workspace',
    profileRevision: input.profileRevision,
    ...(conversationId !== undefined ? { conversationId } : {}),
    ...(memberPersonaId ? { memberPersonaId } : {}),
  };
  return { ok: true, identity };
}

export function scopeIdentitiesEqual(left: ScopeIdentity, right: ScopeIdentity): boolean {
  if (left.binding !== right.binding) return false;
  if (left.profileRevision !== right.profileRevision) return false;
  if ((left.conversationId ?? null) !== (right.conversationId ?? null)) return false;
  if ((left.memberPersonaId ?? undefined) !== (right.memberPersonaId ?? undefined)) return false;
  if (left.binding === 'workspace' && right.binding === 'workspace') return true;
  if (left.binding !== 'project' || right.binding !== 'project') return false;
  return (
    left.projectId === right.projectId &&
    (left.branchId ?? undefined) === (right.branchId ?? undefined) &&
    (left.targetObjectId ?? undefined) === (right.targetObjectId ?? undefined)
  );
}

function newLockNonce(): string {
  return typeof crypto !== 'undefined' && crypto.randomUUID
    ? crypto.randomUUID()
    : `lock:${Date.now()}:${Math.random().toString(16).slice(2)}`;
}

/**
 * 配置/范围选择 → 锁定身份。不授予执行权。
 * 重新选择会重置首次请求 pending/committed，避免旧 nonce 串台。
 */
export function lockScopeIdentity(
  input: ScopeIdentityInput,
  meta?: { lockNonce?: string; lockedAt?: string },
): ScopeIdentityGate {
  const built = buildScopeIdentity(input);
  if (!built.ok) return gate('missing', null, false, built.message);
  const lock: ScopeIdentityLockState = {
    identity: built.identity,
    lockNonce: meta?.lockNonce ?? newLockNonce(),
    lockedAt: meta?.lockedAt ?? new Date().toISOString(),
    pendingNonce: null,
    committedNonce: null,
  };
  return gate('ok', lock, false);
}

/** 配置刷新后回读：必须同一身份与版本；否则 mismatch，不 invent 替代。 */
export function rereadScopeIdentity(
  lock: ScopeIdentityLockState | null,
  refreshed: ScopeIdentityInput,
): ScopeIdentityGate {
  if (!lock) return gate('unordered', null, false);
  const built = buildScopeIdentity(refreshed);
  if (!built.ok) return gate('missing', lock, false, built.message);
  if (!scopeIdentitiesEqual(lock.identity, built.identity)) {
    return gate('identity_mismatch', lock, false);
  }
  return gate('ok', lock, false);
}

/**
 * 首次/后续显式请求门禁。
 * - 无锁 → unordered
 * - 身份不一致 → identity_mismatch
 * - 已接受首次的同 nonce 重放 → duplicate
 * - 首次 pending 时换 nonce → duplicate（防双开）
 * - 首次 ok → 写入 pendingNonce（调用方在回执确认后 acknowledge）
 */
export function assertScopeFirstRequest(
  lock: ScopeIdentityLockState | null,
  request: ScopeIdentityInput,
  requestNonce: string,
): ScopeIdentityGate {
  const nonce = cleanId(requestNonce);
  if (!nonce) return gate('missing', lock, false);

  if (!lock) return gate('unordered', null, false);

  const built = buildScopeIdentity(request);
  if (!built.ok) return gate('missing', lock, false, built.message);

  if (!scopeIdentitiesEqual(lock.identity, built.identity)) {
    return gate('identity_mismatch', lock, false);
  }

  if (lock.committedNonce) {
    if (lock.committedNonce === nonce) {
      return gate('duplicate', lock, false);
    }
    // 后续请求：身份已核对，允许发送（非首次双开）
    return gate('ok', lock, true);
  }

  if (lock.pendingNonce) {
    if (lock.pendingNonce === nonce) {
      // 同 nonce 重试（回执未确认）——允许同一首次请求续送，不双开
      return gate('ok', lock, true);
    }
    return gate('duplicate', lock, false);
  }

  const next: ScopeIdentityLockState = { ...lock, pendingNonce: nonce };
  return gate('ok', next, true);
}

/** HTTP/runtime 接受首次请求后确认；不生成新身份。 */
export function acknowledgeScopeFirstRequest(
  lock: ScopeIdentityLockState | null,
  requestNonce: string,
): ScopeIdentityGate {
  if (!lock) return gate('unordered', null, false);
  const nonce = cleanId(requestNonce);
  if (!nonce) return gate('missing', lock, false);
  if (lock.committedNonce && lock.committedNonce !== nonce) {
    return gate('duplicate', lock, false);
  }
  if (lock.pendingNonce && lock.pendingNonce !== nonce && !lock.committedNonce) {
    return gate('duplicate', lock, false);
  }
  if (!lock.pendingNonce && !lock.committedNonce) {
    return gate('unordered', lock, false);
  }
  const next: ScopeIdentityLockState = {
    ...lock,
    pendingNonce: null,
    committedNonce: lock.committedNonce ?? nonce,
  };
  return gate('ok', next, false);
}

/**
 * 原请求恢复：只回传已有身份，绝不 invent 替代 project/revision。
 * 缺字段 → missing。
 */
export function recoverOriginalScopeIdentity(
  original: ScopeIdentityInput | ScopeIdentity | null | undefined,
): ScopeIdentityGate {
  if (!original) return gate('missing', null, false);
  if ('binding' in original) {
    const lock: ScopeIdentityLockState = {
      identity: original,
      lockNonce: newLockNonce(),
      lockedAt: new Date().toISOString(),
      pendingNonce: null,
      committedNonce: null,
    };
    return gate('ok', lock, false);
  }
  return lockScopeIdentity(original);
}

/** 供 UI data-attr / 测试断言 */
export function scopeIdentityDataProps(kind: ScopeIdentityKind): {
  [SCOPE_IDENTITY_DATA_ATTR]: ScopeIdentityKind;
} {
  return { [SCOPE_IDENTITY_DATA_ATTR]: kind };
}