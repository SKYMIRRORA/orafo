/** Product workbench detail-panel hard-save honesty (Track3 Batch46).
 * Ctrl+S / project.save and detail editors: success never claimed on failure; failure visible;
 * empty/unready ≠ saved ≠ failed ≠ 401/403. Soft/preview/partial-preview save UX is KEEP PARTIAL —
 * do not rewrite share-prepare preview, film-continuity local patch, director localStorage, or
 * script-setter temp preview. Dedupe B23–26 workbench/task, B45 tip inventory, B36–42 composer/mutate.
 */
import { shownError } from './shown-error';

export type WorkbenchDetailSaveOutcomeKind =
  | 'unready'
  | 'success'
  | 'failure'
  | 'emptyUnsaved'
  | 'noPermission'
  | 'busy';

/**
 * Classify a hard detail-save attempt. Prefer success / unready / busy / emptyUnsaved /
 * 401-403 noPermission / else failure. Soft preview outcomes are out of scope (KEEP PARTIAL).
 */
export function workbenchDetailSaveOutcomeKind(input: {
  succeeded?: boolean;
  unready?: boolean;
  busy?: boolean;
  emptyUnsaved?: boolean;
  accessRevoked?: boolean;
  httpStatus?: number | null;
  code?: string | null;
  detail?: string | null;
}): WorkbenchDetailSaveOutcomeKind {
  if (input.succeeded) return 'success';
  if (input.unready) return 'unready';
  if (input.busy) return 'busy';
  if (input.emptyUnsaved) return 'emptyUnsaved';

  const status = input.httpStatus ?? null;
  const code = (input.code ?? '').toLowerCase();
  const detail = (input.detail ?? '').trim();

  if (
    input.accessRevoked ||
    status === 401 ||
    status === 403 ||
    code === 'auth_scope_changed' ||
    code === 'auth_revoked' ||
    /权限|请重新核对当前账号|账号或工程范围|auth[_ ]?(scope|revoked)/i.test(detail)
  ) {
    return 'noPermission';
  }
  return 'failure';
}

const FAIL_PREFIX = /^保存失败[：:]/;
const UNREADY_PREFIX = /^保存还没/;

/**
 * Hard detail-save failure toast label. Never claims success. Avoids double `保存失败：` when
 * store.save already prefixed the Chinese message. Unready copy is left intact.
 */
export function detailSaveFailureToastLabel(error: unknown, fallback = '请再试一次'): string {
  const body = shownError(error, fallback);
  if (FAIL_PREFIX.test(body) || UNREADY_PREFIX.test(body)) return body;
  return `保存失败：${body}`;
}

export function workbenchDetailSaveFailureMustBeVisible(): boolean {
  return true;
}

export function workbenchDetailSaveMayFakeSuccess(): boolean {
  return false;
}

/** Soft/preview/partial-preview paths stay intentional PARTIAL — do not knife them in Batch46. */
export function workbenchDetailSoftPreviewKeepPartial(): boolean {
  return true;
}

/** store.save catch-all collapses transport status; permission channel is sync.blocked / recover onError + CreationVersionSaveEntry. */
export function workbenchDetailSavePermissionViaStoreCatchAll(): boolean {
  return false;
}

export const WORKBENCH_DETAIL_SAVE_UNREADY_LABEL = '保存还没接上';
export const WORKBENCH_DETAIL_SAVE_SUCCESS_LABEL = '已保存';
