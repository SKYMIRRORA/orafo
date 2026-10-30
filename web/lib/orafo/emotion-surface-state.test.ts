import { describe, expect, it } from 'vitest';
import {
  EMOTION_WALKABLE_NOT_CLOSED_LOOP,
  emotionComparisonSurface,
  emotionWalkableNotClosedLoopNotice,
  emotionWorkspaceSurface,
} from './emotion-surface-state';

describe('emotion-surface-state', () => {
  it('classifies workspace loading and load-error before ready', () => {
    expect(
      emotionWorkspaceSurface({
        busy: true,
        error: '',
        ready: false,
        sourceText: '',
        beatCount: 0,
      }).kind,
    ).toBe('loading');
    const failed = emotionWorkspaceSurface({
      busy: false,
      error: '网络中断',
      ready: false,
      sourceText: '',
      beatCount: 0,
    });
    expect(failed.kind).toBe('load-error');
    expect(failed.showForm).toBe(false);
    expect(failed.canOpenComparison).toBe(false);
  });

  it('classifies ready empty source and empty beats', () => {
    expect(
      emotionWorkspaceSurface({
        busy: false,
        error: '',
        ready: true,
        sourceText: '',
        beatCount: 0,
      }).kind,
    ).toBe('ready-empty-source');
    const emptyBeats = emotionWorkspaceSurface({
      busy: false,
      error: '',
      ready: true,
      sourceText: '原稿',
      beatCount: 0,
    });
    expect(emptyBeats.kind).toBe('ready-empty-beats');
    expect(emptyBeats.canOpenComparison).toBe(false);
  });

  it('allows comparison only when ready with beats', () => {
    const ready = emotionWorkspaceSurface({
      busy: false,
      error: '',
      ready: true,
      sourceText: '原稿',
      beatCount: 2,
    });
    expect(ready.kind).toBe('ready');
    expect(ready.canOpenComparison).toBe(true);
  });

  it('hides busy placeholder when comparison load failed', () => {
    const failed = emotionComparisonSurface({
      busy: false,
      error: '登录或数据服务已变化',
      hasContext: false,
      beatCount: 0,
    });
    expect(failed.kind).toBe('load-error');
    expect(failed.showBusyPlaceholder).toBe(false);
    expect(failed.message).toContain('本机候选不会显示');
  });

  it('shows empty-beats gate inside comparison when context has no beats', () => {
    const empty = emotionComparisonSurface({
      busy: false,
      error: '',
      hasContext: true,
      beatCount: 0,
    });
    expect(empty.kind).toBe('ready-empty-beats');
    expect(empty.canStartComparison).toBe(false);
  });

  it('lists walkable-not-closed-loop items without claiming completion', () => {
    expect(EMOTION_WALKABLE_NOT_CLOSED_LOOP).toEqual([
      '图像区域比较',
      '音视频区间比较',
      '观众反馈采集',
    ]);
    expect(emotionWalkableNotClosedLoopNotice()).toContain('未接闭环');
    expect(emotionWalkableNotClosedLoopNotice()).toContain('图像区域比较');
  });
});
