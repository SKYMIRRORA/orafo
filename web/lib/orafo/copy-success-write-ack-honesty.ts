/**
 * A23-N06 — 复制成功须等写入回执 (thin honesty).
 *
 * Clipboard / file / workspace copy success UI must wait for write
 * acknowledgment (receipt). Fire-and-forget writes must NOT toast or
 * present success while still pending. Failure must NOT silently look
 * like success.
 *
 * States: pending | acked | failed
 * gateCopySuccess.allowSuccess === true ONLY when writeState === 'acked'.
 *
 * Does not invent payment, Decision, GPU, or botbot messaging behavior.
 */

export const COPY_SUCCESS_WRITE_ACK_ATTR =
  'data-copy-success-write-ack' as const;

/** Write acknowledgment lifecycle for a copy attempt. */
export type CopyWriteAckState = 'pending' | 'acked' | 'failed';

export type CopySuccessOutcome =
  | 'success_after_ack'
  | 'pending_not_success'
  | 'failed_not_success'
  | 'early_success_blocked'
  | 'not_assessable';

export type CopySuccessAssessment = {
  outcome: CopySuccessOutcome;
  writeState: CopyWriteAckState | 'unknown';
  /**
   * true ONLY when writeState === 'acked'.
   * pending NEVER allows success toast/UI.
   * failed NEVER allows silent success.
   */
  allowSuccess: boolean;
  mismatches: string[];
  message: string;
  dataAttr: typeof COPY_SUCCESS_WRITE_ACK_ATTR;
  dataState: CopyWriteAckState | 'unknown';
};

export type GateCopySuccessResult = {
  allow: boolean;
  assessment: CopySuccessAssessment;
};

function cleanState(value: unknown): CopyWriteAckState | undefined {
  if (value === 'pending' || value === 'acked' || value === 'failed') return value;
  return undefined;
}

/**
 * Map a settled write promise / API availability onto ack state.
 * - no write API → failed (cannot acknowledge)
 * - pending / unsettled → pending
 * - fulfilled → acked
 * - rejected → failed
 */
export function resolveCopyWriteAckState(input: {
  /** Explicit state when caller already knows it. */
  writeState?: CopyWriteAckState | null;
  /** Clipboard / store write API present. false → failed. */
  hasWriteApi?: boolean | null;
  /** Promise settlement when known. */
  settled?: 'pending' | 'fulfilled' | 'rejected' | null;
}): CopyWriteAckState {
  if (input.hasWriteApi === false) return 'failed';
  const explicit = cleanState(input.writeState);
  if (explicit) return explicit;
  if (input.settled === 'fulfilled') return 'acked';
  if (input.settled === 'rejected') return 'failed';
  if (input.settled === 'pending') return 'pending';
  return 'pending';
}

export function assessCopySuccessWriteAck(input: {
  writeState?: CopyWriteAckState | null;
  hasWriteApi?: boolean | null;
  settled?: 'pending' | 'fulfilled' | 'rejected' | null;
  /**
   * Caller already presented / intends to present success UI
   * (toast.success / "已复制") before or without ack.
   */
  claimSuccess?: boolean;
}): CopySuccessAssessment {
  const hasAny =
    input.writeState != null ||
    input.hasWriteApi != null ||
    input.settled != null ||
    input.claimSuccess != null;

  if (!hasAny) {
    return {
      outcome: 'not_assessable',
      writeState: 'unknown',
      allowSuccess: false,
      mismatches: ['no_write_ack_input'],
      message: '无写入回执可核对，不得报复制成功',
      dataAttr: COPY_SUCCESS_WRITE_ACK_ATTR,
      dataState: 'unknown',
    };
  }

  const writeState = resolveCopyWriteAckState(input);
  const claim = input.claimSuccess === true;

  if (writeState === 'acked') {
    return {
      outcome: 'success_after_ack',
      writeState,
      allowSuccess: true,
      mismatches: [],
      message: '写入已回执，可以报告复制成功',
      dataAttr: COPY_SUCCESS_WRITE_ACK_ATTR,
      dataState: writeState,
    };
  }

  if (writeState === 'pending') {
    return {
      outcome: claim ? 'early_success_blocked' : 'pending_not_success',
      writeState,
      allowSuccess: false,
      mismatches: claim
        ? ['success_before_write_ack', 'pending_not_success']
        : ['pending_not_success'],
      message: '写入尚未回执，pending 不等于复制成功',
      dataAttr: COPY_SUCCESS_WRITE_ACK_ATTR,
      dataState: writeState,
    };
  }

  // failed
  return {
    outcome: claim ? 'early_success_blocked' : 'failed_not_success',
    writeState: 'failed',
    allowSuccess: false,
    mismatches: claim
      ? ['success_on_failed_write', 'failed_not_success']
      : ['failed_not_success'],
    message: '写入失败或不可用，不得静默报复制成功',
    dataAttr: COPY_SUCCESS_WRITE_ACK_ATTR,
    dataState: 'failed',
  };
}

/**
 * Gate: allow success toast/UI ONLY after write acknowledgment.
 * pending ≠ success; failed ≠ silent success.
 */
export function gateCopySuccess(input: {
  writeState?: CopyWriteAckState | null;
  hasWriteApi?: boolean | null;
  settled?: 'pending' | 'fulfilled' | 'rejected' | null;
  claimSuccess?: boolean;
}): GateCopySuccessResult {
  const assessment = assessCopySuccessWriteAck(input);
  return { allow: assessment.allowSuccess, assessment };
}

/** Honest success copy — only use after gate.allow. */
export const COPY_SUCCESS_AFTER_ACK_NOTE = '已复制' as const;

/** Pending must not reuse success wording. */
export const COPY_PENDING_NOTE = '正在写入剪贴板…' as const;

/** Failed write — never silent success. */
export const COPY_FAILED_NOTE =
  '复制未确认，写入失败；可改选手动选中复制' as const;

/** No clipboard / write API. */
export const COPY_UNAVAILABLE_NOTE =
  '系统剪贴板不可用；本页内存副本仍可粘贴' as const;

export function copySuccessNotice(writeState: CopyWriteAckState): string {
  if (writeState === 'acked') return COPY_SUCCESS_AFTER_ACK_NOTE;
  if (writeState === 'pending') return COPY_PENDING_NOTE;
  return COPY_FAILED_NOTE;
}

/** DOM / React data-attr helper for copy write-ack state. */
export function copySuccessWriteAckDataProps(
  writeState: CopyWriteAckState | null | undefined,
): { [COPY_SUCCESS_WRITE_ACK_ATTR]?: CopyWriteAckState } {
  const state = cleanState(writeState);
  if (!state) return {};
  return { [COPY_SUCCESS_WRITE_ACK_ATTR]: state };
}
