import type { AudioFades, Clip } from '../../editor-core/src/domain.ts';
/** A trim selects a window from the original envelope; it never restarts a fade. */
export function validateClipAudioFades(clip:Clip):AudioFades|null {
  const f=clip.audioFades;if(f==null)return null;
  if(Object.keys(f).sort().join(',')!=='basisDurationTick,curve,fadeInTick,fadeOutTick,offsetTick,schemaVersion'||f.schemaVersion!==1||f.curve!=='linear-amplitude'||clip.kind!=='media'||clip.timebase!==1000||clip.sourceTimebase!==1000||![f.basisDurationTick,f.offsetTick,f.fadeInTick,f.fadeOutTick,clip.durationTick].every(n=>Number.isSafeInteger(n)&&n>=0)||f.basisDurationTick<1||f.basisDurationTick>3600000||clip.durationTick<1||f.offsetTick>f.basisDurationTick-clip.durationTick||f.fadeInTick>f.basisDurationTick-f.fadeOutTick||f.fadeInTick+f.fadeOutTick===0)throw new Error('Invalid audio fade window');
  return f;
}
export function cropClipAudioFades(clip:Clip,offsetTick:number,durationTick:number):AudioFades|null|undefined {
  const f=validateClipAudioFades(clip);if(!f)return clip.audioFades;
  if(!Number.isSafeInteger(offsetTick)||!Number.isSafeInteger(durationTick)||offsetTick<0||durationTick<1||offsetTick>clip.durationTick-durationTick)throw new Error('先清除淡入淡出，再延长并重新设置。');
  return {...f,offsetTick:f.offsetTick+offsetTick};
}
