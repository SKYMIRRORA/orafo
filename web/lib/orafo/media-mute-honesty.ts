/** A26-N06: mute-mode UI/hint for a media element whose contract uses `muted`.
 * Follows actual HTMLMediaElement.muted only.
 * volume===0, paused, and defaultMuted are NOT mute-mode substitutes.
 * Does not play media, swap sources, add audio processing, or promise audibility.
 * Timeline track.muted → gain/silence (timelinePreviewFrame) is a different contract — N/A here.
 */

export type MediaMuteContract = {
  /** Authoritative mute-mode flag (HTMLMediaElement.muted). */
  muted: boolean;
};

export type MediaMuteLookalikes = {
  volume?: number;
  paused?: boolean;
  defaultMuted?: boolean;
};

/** Mute-mode presentation follows `muted` only; lookalikes are accepted and ignored. */
export function isMuteMode(
  media: MediaMuteContract & MediaMuteLookalikes,
): boolean {
  return media.muted === true;
}

export type MuteModePresentation = {
  muteMode: boolean;
  /** True when UI may claim mute mode is on. */
  ariaPressed: boolean;
};

export function muteModePresentation(
  media: MediaMuteContract & MediaMuteLookalikes,
): MuteModePresentation {
  const muteMode = isMuteMode(media);
  return { muteMode, ariaPressed: muteMode };
}