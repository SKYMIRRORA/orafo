import type { CreativeEntity, Scope } from './domain.ts';

export type Surface = 'canvas' | 'storyboard' | 'timeline' | 'image' | 'text' | 'audio' | 'design' | 'overview' | 'brief';
export interface Camera { x: number; y: number; zoom: number }
export interface CanvasPoint { x: number; y: number; space: 'canvas' }
export interface ScreenPoint { x: number; y: number; space: 'screen' }
export interface Rect { x: number; y: number; width: number; height: number }
export type LocalSelection =
  | { kind: 'objects'; ids: readonly string[] }
  | { kind: 'region'; sourceTakeId: string; sourceRevision: number; coordinateSpace: 'source-pixels'; rect: Rect }
  | { kind: 'time'; usageId: string; startTick: number; endTick: number; timebase: number }
  | { kind: 'text'; entityId: string; revision: number; start: number; end: number };
export interface WorkContext {
  projectId: string; branchId: string; surface: Surface;
  entityId?: string; usageRef?: { kind: 'clip' | 'sequence-item' | 'board-item'; id: string };
  revisionRef?: number; takeId?: string; localSelection?: LocalSelection;
  activeRevisionRef?: string; scopeRef?: string; draftRef?: string;
  returnContext?: { surface: Surface; entityId?: string; usageId?: string; camera?: Camera; playheadTick?: number };
}
export interface SelectionState { surface: Surface; ids: readonly string[]; primaryId?: string }
export const createSelection = (surface: Surface, ids: readonly string[] = []): SelectionState => ({ surface, ids: [...new Set(ids)], primaryId: ids.at(-1) });
export const clearSelection = (state: SelectionState): SelectionState => createSelection(state.surface);
export function toggleSelection(state: SelectionState, id: string, additive = false): SelectionState {
  if (!additive) return createSelection(state.surface, [id]);
  return createSelection(state.surface, state.ids.includes(id) ? state.ids.filter(item => item !== id) : [...state.ids, id]);
}
export interface FrozenScope extends Scope {
  projectId: string; branchId: string; expectedRevisions: Readonly<Record<string, number>>;
  context: Readonly<WorkContext>;
}
function deepFreeze<T>(value: T): T {
  if (value && typeof value === 'object') { Object.freeze(value); for (const child of Object.values(value)) deepFreeze(child); }
  return value;
}
/** Resolve once at submission. Async completions never inspect live selection to locate their result. */
export function freezeScope(context: WorkContext, entityIds: readonly string[], entities: readonly CreativeEntity[], usageIds: readonly string[] = []): FrozenScope {
  const ids = [...new Set(entityIds)];
  const index = new Map(entities.map(entity => [entity.id, entity]));
  const expectedRevisions: Record<string, number> = {};
  for (const id of ids) {
    const entity = index.get(id);
    if (!entity) throw new Error(`Target ${id} no longer exists`);
    if (entity.projectId !== context.projectId || entity.branchId !== context.branchId) throw new Error(`Target ${id} is outside this work context`);
    expectedRevisions[id] = entity.revision;
  }
  return deepFreeze(structuredClone({ projectId: context.projectId, branchId: context.branchId, entityIds: ids, usageIds: [...new Set(usageIds)], expectedRevisions, context }));
}
export interface PlayContext {
  timelineId: string; timelineRevision: number; tick: number; timebase: number;
  playing: boolean; activeUsageIds: readonly string[]; followPlayback: boolean;
}
/** Changing inspected media invalidates pixel selection, but its draft remains addressable. */
export function inspectTake(context: WorkContext, takeId: string, revision: number): WorkContext {
  const local = context.localSelection;
  const stillValid = local?.kind !== 'region' || (local.sourceTakeId === takeId && local.sourceRevision === revision);
  return { ...context, takeId, revisionRef: revision, localSelection: stillValid ? local : undefined };
}
export function screenToCanvas(point: ScreenPoint, camera: Camera): CanvasPoint {
  assertCamera(camera); return { x: (point.x - camera.x) / camera.zoom, y: (point.y - camera.y) / camera.zoom, space: 'canvas' };
}
export function canvasToScreen(point: CanvasPoint, camera: Camera): ScreenPoint {
  assertCamera(camera); return { x: point.x * camera.zoom + camera.x, y: point.y * camera.zoom + camera.y, space: 'screen' };
}
function assertCamera(camera: Camera): void {
  if (![camera.x, camera.y, camera.zoom].every(Number.isFinite) || camera.zoom <= 0) throw new Error('Invalid camera');
}
export function zoomAt(camera: Camera, anchor: ScreenPoint, zoom: number, limits = { min: 0.1, max: 4 }): Camera {
  if (!Number.isFinite(zoom) || limits.min <= 0 || limits.max < limits.min) throw new Error('Invalid zoom');
  const world = screenToCanvas(anchor, camera); const clamped = Math.max(limits.min, Math.min(limits.max, zoom));
  return { x: anchor.x - world.x * clamped, y: anchor.y - world.y * clamped, zoom: clamped };
}
export function fitBounds(bounds: Rect, viewport: { width: number; height: number }, padding = 64): Camera {
  if (bounds.width < 0 || bounds.height < 0 || viewport.width <= padding * 2 || viewport.height <= padding * 2) throw new Error('Invalid fit bounds');
  const zoom = Math.max(0.1, Math.min(2, (viewport.width - padding * 2) / Math.max(1, bounds.width), (viewport.height - padding * 2) / Math.max(1, bounds.height)));
  return { x: viewport.width / 2 - (bounds.x + bounds.width / 2) * zoom, y: viewport.height / 2 - (bounds.y + bounds.height / 2) * zoom, zoom };
}
export function boundsOf(items: readonly Rect[]): Rect | null {
  if (!items.length) return null;
  const x = Math.min(...items.map(item => item.x)); const y = Math.min(...items.map(item => item.y));
  return { x, y, width: Math.max(...items.map(item => item.x + item.width)) - x, height: Math.max(...items.map(item => item.y + item.height)) - y };
}
export function marqueeSelect<T extends Rect & { id: string; hidden?: boolean }>(items: readonly T[], region: Rect, policy: 'intersect' | 'contain' = 'intersect'): string[] {
  return items.filter(item => !item.hidden && (policy === 'contain'
    ? item.x >= region.x && item.y >= region.y && item.x + item.width <= region.x + region.width && item.y + item.height <= region.y + region.height
    : item.x <= region.x + region.width && item.x + item.width >= region.x && item.y <= region.y + region.height && item.y + item.height >= region.y)).map(item => item.id);
}
