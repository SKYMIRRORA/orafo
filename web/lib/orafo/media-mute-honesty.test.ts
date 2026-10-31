import { describe, expect, it } from 'vitest';
import { isMuteMode, muteModePresentation } from './media-mute-honesty';

describe('isMuteMode', () => {
  it('follows muted===true as mute mode', () => {
    expect(isMuteMode({ muted: true })).toBe(true);
  });

  it('follows muted===false as not mute mode', () => {
    expect(isMuteMode({ muted: false })).toBe(false);
  });

  it('does not treat volume===0 as mute mode', () => {
    expect(isMuteMode({ muted: false, volume: 0 })).toBe(false);
    expect(isMuteMode({ muted: true, volume: 1 })).toBe(true);
  });

  it('does not treat paused as mute mode', () => {
    expect(isMuteMode({ muted: false, paused: true })).toBe(false);
    expect(isMuteMode({ muted: true, paused: false })).toBe(true);
  });

  it('does not treat defaultMuted as mute mode substitute', () => {
    expect(isMuteMode({ muted: false, defaultMuted: true })).toBe(false);
    expect(isMuteMode({ muted: true, defaultMuted: false })).toBe(true);
  });

  it('ignores combined lookalikes when muted is false', () => {
    expect(
      isMuteMode({
        muted: false,
        volume: 0,
        paused: true,
        defaultMuted: true,
      }),
    ).toBe(false);
  });
});

describe('muteModePresentation', () => {
  it('keeps muteMode and ariaPressed in agreement from muted', () => {
    expect(muteModePresentation({ muted: true, volume: 0 })).toEqual({
      muteMode: true,
      ariaPressed: true,
    });
    expect(muteModePresentation({ muted: false, volume: 0, paused: true })).toEqual({
      muteMode: false,
      ariaPressed: false,
    });
  });
});