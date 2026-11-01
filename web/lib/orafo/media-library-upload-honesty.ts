/** Media-library upload/import honesty: fail ≠ empty ≠ auth ≠ completed/ready.
 * Prefer this over mutating libraryError (PAL libraryError KEEP as PARK).
 * Extends list-load-honesty classifiers for asset-adjacent upload surfaces.
 * Deepen: retrying ≠ failed-after-retry ≠ completed; insufficient-storage ≠ generic load-error.
 */
import { OrafoApiError } from './http';
import { classifyListLoadFail, type ListLoadFailKind } from './list-load-honesty';
import { libraryError, type LibraryUpload } from './media-library';

export type LibraryUploadOutcomeKind =
  | 'completed'
  | 'still-checking'
  | 'retrying'
  | 'failed'
  | 'failed-after-retry'
  | 'cancelled'
  | 'expired'
  | 'unauthorized'
  | 'forbidden'
  | 'insufficient-storage'
  | 'load-error';

export type LibraryUploadHonesty = {
  kind: LibraryUploadOutcomeKind;
  role: 'alert' | 'status';
  message: string;
  /** True only for verified completed registration — never fail/auth/empty/retrying. */
  mayShowSuccess: boolean;
};

export function isStorageQuotaCode(code?: string | null): boolean {
  return code === 'storage_quota_exceeded';
}

export function isStorageQuotaError(error: unknown): boolean {
  return error instanceof OrafoApiError && isStorageQuotaCode(error.code);
}

export function classifyLibraryUploadState(
  state: LibraryUpload['state'],
): Exclude<
  LibraryUploadOutcomeKind,
  'unauthorized' | 'forbidden' | 'load-error' | 'insufficient-storage' | 'retrying' | 'failed-after-retry'
> {
  if (state === 'completed') return 'completed';
  if (state === 'checking' || state === 'uploading') return 'still-checking';
  if (state === 'failed') return 'failed';
  if (state === 'cancelled') return 'cancelled';
  return 'expired';
}

const INSUFFICIENT_STORAGE_MESSAGE =
  '工作室可用空间不足，原件未登记。这不是通用加载/上传失败，也不是上传成功。';

/** finishLibraryUpload result honesty — terminal fail must not land as success/status-green. */
export function libraryUploadFinishHonesty(
  done: Pick<LibraryUpload, 'state' | 'errorCode'>,
): LibraryUploadHonesty {
  const kind = classifyLibraryUploadState(done.state);
  if (kind === 'completed') {
    return {
      kind,
      role: 'status',
      message: '原件校验通过，已登记素材。',
      mayShowSuccess: true,
    };
  }
  if (kind === 'still-checking') {
    return {
      kind,
      role: 'status',
      message: '原件仍在校验，请刷新状态。这不是上传成功。',
      mayShowSuccess: false,
    };
  }
  if (kind === 'failed') {
    if (isStorageQuotaCode(done.errorCode)) {
      return {
        kind: 'insufficient-storage',
        role: 'alert',
        message: INSUFFICIENT_STORAGE_MESSAGE,
        mayShowSuccess: false,
      };
    }
    return {
      kind,
      role: 'alert',
      message: '原件校验失败，未登记为可用素材。这不是上传成功，也不是空素材。',
      mayShowSuccess: false,
    };
  }
  if (kind === 'cancelled') {
    return {
      kind,
      role: 'alert',
      message: '这项上传已取消，未登记为可用素材。这不是上传成功。',
      mayShowSuccess: false,
    };
  }
  return {
    kind: 'expired',
    role: 'alert',
    message: '这项上传已过期，未登记为可用素材。这不是上传成功。',
    mayShowSuccess: false,
  };
}

/** Upload/import thrown errors: 401 ≠ 403 ≠ insufficient-storage ≠ generic libraryError; never success. */
export function libraryUploadErrorHonesty(error: unknown): LibraryUploadHonesty {
  const fail = classifyListLoadFail({ error });
  if (fail === 'unauthorized') {
    return {
      kind: 'unauthorized',
      role: 'alert',
      message: '登录已失效，上传/素材操作无法完成（401）。这不是上传成功，也不是空素材。',
      mayShowSuccess: false,
    };
  }
  if (fail === 'forbidden') {
    return {
      kind: 'forbidden',
      role: 'alert',
      message: '当前账户无权完成上传/素材操作（403）。这不是上传成功，也不是空素材。',
      mayShowSuccess: false,
    };
  }
  if (isStorageQuotaError(error)) {
    return {
      kind: 'insufficient-storage',
      role: 'alert',
      message: INSUFFICIENT_STORAGE_MESSAGE,
      mayShowSuccess: false,
    };
  }
  return {
    kind: 'load-error',
    role: 'alert',
    message: libraryError(error),
    mayShowSuccess: false,
  };
}

/**
 * Resume/retry attempt honesty for WorkspaceAssets / AssetUpload.
 * retrying ≠ failed-after-retry ≠ completed — never paint retry failure as green success.
 */
export function libraryUploadRetryHonesty(input: {
  outcome: 'retrying' | 'failed-after-retry' | 'completed';
  error?: unknown;
}): LibraryUploadHonesty {
  if (input.outcome === 'retrying') {
    return {
      kind: 'retrying',
      role: 'status',
      message: '正在重试传输，尚未完成登记。这不是上传成功。',
      mayShowSuccess: false,
    };
  }
  if (input.outcome === 'completed') {
    return {
      kind: 'completed',
      role: 'status',
      message: '原件校验通过，已登记素材。',
      mayShowSuccess: true,
    };
  }
  const fromError = input.error !== undefined ? libraryUploadErrorHonesty(input.error) : null;
  if (fromError?.kind === 'insufficient-storage') {
    return {
      kind: 'insufficient-storage',
      role: 'alert',
      message: '重试后仍因工作室空间不足未能登记。这不是上传成功，也不是通用传输失败。',
      mayShowSuccess: false,
    };
  }
  if (fromError?.kind === 'unauthorized' || fromError?.kind === 'forbidden') {
    return fromError;
  }
  return {
    kind: 'failed-after-retry',
    role: 'alert',
    message: fromError
      ? `重试后仍未完成：${fromError.message}这不是上传成功。`
      : '重试后仍未完成登记。这不是上传成功，也不是校验已通过。',
    mayShowSuccess: false,
  };
}

export type TransferUploadRowHonesty = {
  kind: LibraryUploadOutcomeKind;
  role: 'alert' | 'status';
  label: string;
  detail?: string;
  /** Only true when server state is verified completed — drives Check / is-complete chrome. */
  showCompleteChrome: boolean;
  mayShowSuccess: boolean;
};

/** TransferCenter row: completed chrome only for completed; quota fail ≠ generic fail; pending ≠ done. */
export function transferUploadRowHonesty(
  item: Pick<LibraryUpload, 'state' | 'errorCode'>,
): TransferUploadRowHonesty {
  if (item.state === 'completed') {
    return {
      kind: 'completed',
      role: 'status',
      label: '已登记原件',
      showCompleteChrome: true,
      mayShowSuccess: true,
    };
  }
  if (item.state === 'uploading' || item.state === 'checking') {
    return {
      kind: 'still-checking',
      role: 'status',
      label: item.state === 'uploading' ? '等待继续上传' : '等待完成校验',
      detail: '传输尚未完成，不要当作已登记。',
      showCompleteChrome: false,
      mayShowSuccess: false,
    };
  }
  if (item.state === 'failed') {
    if (isStorageQuotaCode(item.errorCode)) {
      return {
        kind: 'insufficient-storage',
        role: 'alert',
        label: '空间不足',
        detail: '工作室可用空间不足，原件未登记。这不是通用校验失败，也不是上传成功。',
        showCompleteChrome: false,
        mayShowSuccess: false,
      };
    }
    return {
      kind: 'failed',
      role: 'alert',
      label: '校验失败',
      detail: '校验未通过，请在原项目核对原件。这不是上传成功。',
      showCompleteChrome: false,
      mayShowSuccess: false,
    };
  }
  if (item.state === 'cancelled') {
    return {
      kind: 'cancelled',
      role: 'alert',
      label: '已取消',
      detail: '这项上传已取消，未登记为可用素材。',
      showCompleteChrome: false,
      mayShowSuccess: false,
    };
  }
  return {
    kind: 'expired',
    role: 'alert',
    label: '已过期',
    detail: '这项上传已过期，未登记为可用素材。',
    showCompleteChrome: false,
    mayShowSuccess: false,
  };
}

/** Stopped-upload history line for WorkspaceAssets: quota code ≠ bare failed label. */
export function libraryUploadStoppedLabel(item: Pick<LibraryUpload, 'state' | 'errorCode'>): string {
  if (item.state === 'failed' && isStorageQuotaCode(item.errorCode)) return '空间不足 · 未登记';
  if (item.state === 'failed') return '校验失败';
  if (item.state === 'cancelled') return '已取消';
  if (item.state === 'expired') return '已过期';
  return item.state;
}

export type TransferUploadsLoadHonesty = {
  kind: ListLoadFailKind;
  role: 'alert';
  title: string;
  body: string;
  action: string;
};

/** TransferCenter upload-list load: empty ≠ 401 ≠ 403 ≠ retryable load-error. */
export function transferUploadsLoadHonestyFromKind(kind: ListLoadFailKind): TransferUploadsLoadHonesty {
  if (kind === 'unauthorized') {
    return {
      kind,
      role: 'alert',
      title: '登录已失效，无法读取上传记录（401）',
      body: '这不是空传输列表，也不是服务连接失败。请恢复登录后再查看上传记录。',
      action: '重新读取',
    };
  }
  if (kind === 'forbidden') {
    return {
      kind,
      role: 'alert',
      title: '当前账户无权读取上传记录（403）',
      body: '这不是空传输列表，也不是网络加载失败。请核对工作室权限。',
      action: '重新读取',
    };
  }
  return {
    kind: 'load-error',
    role: 'alert',
    title: '上传记录暂时读不出来',
    body: '检查服务连接后刷新，原上传状态不会因此改变。这不是空列表，也不是权限问题。',
    action: '重新读取',
  };
}

export function transferUploadsLoadHonesty(error: unknown): TransferUploadsLoadHonesty {
  return transferUploadsLoadHonestyFromKind(classifyListLoadFail({ error }));
}

export function transferUploadsMayShowEmpty(input: {
  loading: boolean;
  failKind: ListLoadFailKind | null;
}): boolean {
  return !input.loading && input.failKind === null;
}
