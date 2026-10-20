import type { ScreenPoint } from './context.ts';

export type InteractionMode = 'idle' | 'panning' | 'marquee' | 'dragging' | 'resizing' | 'connecting' | 'text-editing' | 'region-editing' | 'scrubbing';
export interface InteractionState { mode: InteractionMode; pointerId?: number; origin?: ScreenPoint; moved: boolean; composition: boolean; cancelled?: boolean }
export type InteractionEvent =
  | { type: 'begin'; mode: Exclude<InteractionMode, 'idle'>; pointerId?: number; point?: ScreenPoint }
  | { type: 'move'; pointerId: number; point: ScreenPoint; threshold?: number }
  | { type: 'end'; pointerId?: number }
  | { type: 'escape' | 'blur' | 'pointercancel' }
  | { type: 'composition'; active: boolean };
export const idleInteraction = (): InteractionState => ({ mode: 'idle', moved: false, composition: false });
/** The adapter owns pointer capture/release; this reducer determines cancellation and commits. */
export function interactionReducer(state: InteractionState, event: InteractionEvent): InteractionState {
  if (event.type === 'composition') return { ...state, composition: event.active };
  if (event.type === 'escape' || event.type === 'blur' || event.type === 'pointercancel') return { ...idleInteraction(), cancelled: state.mode !== 'idle' };
  if (event.type === 'begin') {
    if (state.composition || state.mode !== 'idle') return state;
    return { mode: event.mode, pointerId: event.pointerId, origin: event.point, moved: false, composition: false };
  }
  if (event.type === 'end') return state.pointerId !== undefined && event.pointerId !== state.pointerId ? state : idleInteraction();
  if (event.type !== 'move') return state;
  if (event.pointerId !== state.pointerId || !state.origin) return state;
  const distance = Math.hypot(event.point.x - state.origin.x, event.point.y - state.origin.y);
  return { ...state, moved: state.moved || distance >= (event.threshold ?? 4) };
}
export interface KeyboardContext { isComposing: boolean; editable: boolean; modalOpen: boolean; mediaOwnsKeys: boolean }
export function canHandleGlobalShortcut(context: KeyboardContext, key: string): boolean {
  if (context.isComposing || context.modalOpen) return false;
  if (context.editable) return false;
  if (context.mediaOwnsKeys && [' ', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(key)) return false;
  return true;
}
