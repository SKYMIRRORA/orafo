/** Honest surface states for emotion workspace / comparison (R-1021-12 thin slice). */

export type EmotionWorkspaceSurfaceKind =
  | 'loading'
  | 'load-error'
  | 'ready'
  | 'ready-empty-source'
  | 'ready-empty-beats';

export type EmotionComparisonSurfaceKind =
  | 'loading'
  | 'load-error'
  | 'ready-empty-beats'
  | 'ready';

/** Rules-defined items that are walkable as disclosure only — not closed-loop UI. */
export const EMOTION_WALKABLE_NOT_CLOSED_LOOP = [
  '图像区域比较',
  '音视频区间比较',
  '观众反馈采集',
] as const;

export function emotionWorkspaceSurface(input: {
  busy: boolean;
  error: string;
  ready: boolean;
  sourceText: string;
  beatCount: number;
}): {
  kind: EmotionWorkspaceSurfaceKind;
  message: string;
  canOpenComparison: boolean;
  showForm: boolean;
} {
  if (!input.ready) {
    if (input.busy) {
      return {
        kind: 'loading',
        message: '正在读取创作意图与原文。',
        canOpenComparison: false,
        showForm: false,
      };
    }
    if (input.error.trim()) {
      return {
        kind: 'load-error',
        message: '创作意图未能读取。请核对登录与权限后重新读取；未保存填写如有草稿会保留。',
        canOpenComparison: false,
        showForm: false,
      };
    }
    return {
      kind: 'loading',
      message: '正在准备创作意图工作区。',
      canOpenComparison: false,
      showForm: false,
    };
  }
  if (!input.sourceText.trim()) {
    return {
      kind: 'ready-empty-source',
      message: '先在剧本中写入原文，再回来标记节拍。',
      canOpenComparison: false,
      showForm: true,
    };
  }
  if (input.beatCount <= 0) {
    return {
      kind: 'ready-empty-beats',
      message: '尚未标记节拍。可先保存意图；比较文字修改需先有已保存节拍。',
      canOpenComparison: false,
      showForm: true,
    };
  }
  return {
    kind: 'ready',
    message: '',
    canOpenComparison: true,
    showForm: true,
  };
}

export function emotionComparisonSurface(input: {
  busy: boolean;
  error: string;
  hasContext: boolean;
  beatCount: number;
}): {
  kind: EmotionComparisonSurfaceKind;
  message: string;
  /** When false, do not show the "正在核对…" placeholder over a failed load. */
  showBusyPlaceholder: boolean;
  canStartComparison: boolean;
} {
  if (!input.hasContext) {
    if (input.error.trim()) {
      return {
        kind: 'load-error',
        message: '无法读取原稿与权限，本机候选不会显示。请返回后重新打开比较。',
        showBusyPlaceholder: false,
        canStartComparison: false,
      };
    }
    return {
      kind: 'loading',
      message: '正在核对当前原稿和读取权限。无法读取时不会显示本机候选。',
      showBusyPlaceholder: true,
      canStartComparison: false,
    };
  }
  if (input.beatCount <= 0) {
    return {
      kind: 'ready-empty-beats',
      message: '请先在创作意图中标记并保存原文节拍，再开始文字修改比较。',
      showBusyPlaceholder: false,
      canStartComparison: false,
    };
  }
  return {
    kind: 'ready',
    message: input.busy ? '正在核对比较原文。' : '',
    showBusyPlaceholder: false,
    canStartComparison: true,
  };
}

export function emotionWalkableNotClosedLoopNotice(): string {
  return `以下能力已在规则中定义，当前仅可查看说明、未接闭环：${EMOTION_WALKABLE_NOT_CLOSED_LOOP.join('、')}。`;
}
