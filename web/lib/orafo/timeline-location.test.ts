import { describe, expect, it } from 'vitest';
import type { FilmTimelineView, TimelineClip } from './timeline';
import { resolveTimelineUsageLocation } from './timeline-location';
const usage = (id: string, startTick: number): TimelineClip => ({ id, takeId: 'same-take', entityId: 'same-node', kind: 'media', trackId: 'picture-track', revision: 3, timebase: 1000, startTick, sourceInTick: 0, durationTick: 1000, volume: 1 });
const view = (): FilmTimelineView => ({ picture: [usage('first', 0), usage('second', 5000)], narration: [], captions: [], durationTick: 6000, titles: {}, shots: [], media: [] });
describe('original usage navigation', () => {
  it('locates exactly the second usage without changing any timeline row', () => {
    const current = view(), before = structuredClone(current);
    expect(resolveTimelineUsageLocation(current, { usageId: 'second', takeId: 'same-take', revision: 3 })).toEqual({ kind: 'picture', id: 'second', startTick: 5000 });
    expect(current).toEqual(before);
  });
  it('refuses a deleted, replaced or edited usage instead of another use of the Take', () => {
    for (const location of [{ usageId: 'deleted', takeId: 'same-take', revision: 3 }, { usageId: 'second', takeId: 'old-take', revision: 3 }, { usageId: 'second', takeId: 'same-take', revision: 2 }]) expect(resolveTimelineUsageLocation(view(), location)).toBeNull();
  });
  it('keeps sound on its original lane and rejects ambiguous identity', () => {
    const current = view(); current.narration = [usage('sound-use', 2000)];
    expect(resolveTimelineUsageLocation(current, { usageId: 'sound-use', takeId: 'same-take', revision: 3 })).toEqual({ kind: 'narration', id: 'sound-use', startTick: 2000 });
    current.narration.push(usage('second', 9000));
    expect(resolveTimelineUsageLocation(current, { usageId: 'second', takeId: 'same-take', revision: 3 })).toBeNull();
  });
  it('does not navigate placeholders or unsafe and unsupported time values', () => {
    for (const patch of [{ kind: 'placeholder' as const }, { timebase: 24 }, { startTick: -1 }, { durationTick: 0 }, { startTick: Number.MAX_SAFE_INTEGER }]) {
      const current = view(); Object.assign(current.picture[1], patch);
      expect(resolveTimelineUsageLocation(current, { usageId: 'second', takeId: 'same-take', revision: 3 })).toBeNull();
    }
  });
});
