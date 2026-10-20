import type { Asset, BoardItem, CreativeEntity, DomainEvent, ProjectSnapshot, Take } from './domain.ts';
import type { Rect } from './context.ts';
export interface ProjectedItem { id: string; placement: BoardItem; entity: CreativeEntity; selectedTake?: Take; asset?: Asset }
/** A board item is one placement. Never use the entity ID as the renderer's node ID. */
export function projectBoard(snapshot: Pick<ProjectSnapshot, 'entities' | 'boardItems' | 'takes' | 'assets'>, boardId?: string): ProjectedItem[] {
  const entities = new Map(snapshot.entities.map(entity => [entity.id, entity]));
  const assets = new Map(snapshot.assets.map(asset => [asset.id, asset]));
  const selected = new Map(snapshot.takes.filter(take => take.selected).map(take => [take.entityId, take]));
  return snapshot.boardItems.filter(item => (!boardId || item.boardId === boardId) && !item.hidden).flatMap(placement => {
    const entity = entities.get(placement.entityId); if (!entity) return [];
    const selectedTake = selected.get(entity.id);
    return [{ id: placement.id, placement, entity, selectedTake, asset: selectedTake ? assets.get(selectedTake.assetId) : undefined }];
  });
}
export interface ProjectionPatch { entities?: CreativeEntity[]; boardItems?: BoardItem[]; takes?: Take[]; assets?: Asset[]; deletedEntityIds?: string[]; deletedBoardItemIds?: string[] }
type Listener = () => void;
/** Small object subscriptions, immutable patches and bounded event deduplication; no React dependency. */
export class ProjectionStore {
  private value: ProjectSnapshot;
  private listeners = new Map<string, Set<Listener>>();
  private seenEvents = new Set<string>();
  private seenOrder: string[] = [];
  private acknowledgedCommands = new Set<string>();
  private objectEventRevisions = new Map<string, number>();
  constructor(snapshot: ProjectSnapshot) { this.value = structuredClone(snapshot); }
  getSnapshot = (): ProjectSnapshot => this.value;
  subscribe = (listener: Listener, objectId = '*'): (() => void) => {
    const set = this.listeners.get(objectId) ?? new Set(); set.add(listener); this.listeners.set(objectId, set);
    return () => { set.delete(listener); if (!set.size) this.listeners.delete(objectId); };
  };
  replace(snapshot: ProjectSnapshot): void { this.value = structuredClone(snapshot); for (const set of this.listeners.values()) for (const listener of set) listener(); }
  hasAcknowledged(commandId: string): boolean { return this.acknowledgedCommands.has(commandId); }
  apply(event: DomainEvent<ProjectionPatch>): 'applied' | 'duplicate' | 'wrong-project' {
    if (event.projectId !== this.value.project.id) return 'wrong-project';
    if (this.seenEvents.has(event.id)) return 'duplicate';
    this.seenEvents.add(event.id); this.seenOrder.push(event.id);
    if (this.seenOrder.length > 5000) this.seenEvents.delete(this.seenOrder.shift()!);
    this.acknowledgedCommands.add(event.commandId);
    if (this.acknowledgedCommands.size > 5000) this.acknowledgedCommands.delete(this.acknowledgedCommands.values().next().value!);
    const patch = event.payload; const touched = new Set<string>();
    const merge = <T extends { id: string; revision?: number }>(old: T[], incoming: T[] | undefined, deleted: string[] = []): T[] => {
      const values = new Map(old.map(item => [item.id, item]));
      for (const id of deleted) {
        if ((this.objectEventRevisions.get(id) ?? -1) > event.revision) continue;
        this.objectEventRevisions.set(id, event.revision); values.delete(id); touched.add(id);
      }
      for (const item of incoming ?? []) {
        if ((this.objectEventRevisions.get(item.id) ?? -1) > event.revision) continue;
        const previous = values.get(item.id);
        if (previous?.revision !== undefined && item.revision !== undefined && previous.revision >= item.revision) continue;
        this.objectEventRevisions.set(item.id, event.revision); values.set(item.id, structuredClone(item)); touched.add(item.id);
      }
      return [...values.values()];
    };
    this.value = { ...this.value,
      entities: merge(this.value.entities, patch.entities, patch.deletedEntityIds),
      boardItems: merge(this.value.boardItems, patch.boardItems, patch.deletedBoardItemIds),
      takes: merge(this.value.takes, patch.takes), assets: merge(this.value.assets, patch.assets),
    };
    const calls = new Set<Listener>(this.listeners.get('*'));
    for (const id of touched) for (const listener of this.listeners.get(id) ?? []) calls.add(listener);
    for (const listener of calls) listener();
    return 'applied';
  }
}
/** Grid index culls offscreen board placements; precise hit-testing still uses actual bounds. */
export class SpatialIndex<T extends Rect & { id: string }> {
  private cells = new Map<string, Set<string>>(); private items = new Map<string, T>();
  private readonly cellSize: number;
  constructor(cellSize = 512) { if (!(cellSize > 0)) throw new Error('Invalid cell size'); this.cellSize = cellSize; }
  private keys(rect: Rect): string[] {
    const keys: string[] = [];
    for (let x = Math.floor(rect.x / this.cellSize); x <= Math.floor((rect.x + rect.width) / this.cellSize); x++)
      for (let y = Math.floor(rect.y / this.cellSize); y <= Math.floor((rect.y + rect.height) / this.cellSize); y++) keys.push(`${x}:${y}`);
    return keys;
  }
  upsert(item: T): void { this.remove(item.id); this.items.set(item.id, item); for (const key of this.keys(item)) { const cell = this.cells.get(key) ?? new Set(); cell.add(item.id); this.cells.set(key, cell); } }
  remove(id: string): void { const old = this.items.get(id); if (!old) return; for (const key of this.keys(old)) { const cell = this.cells.get(key); cell?.delete(id); if (!cell?.size) this.cells.delete(key); } this.items.delete(id); }
  query(rect: Rect): T[] {
    const ids = new Set(this.keys(rect).flatMap(key => [...(this.cells.get(key) ?? [])]));
    return [...ids].map(id => this.items.get(id)!).filter(item => item.x <= rect.x + rect.width && item.x + item.width >= rect.x && item.y <= rect.y + rect.height && item.y + item.height >= rect.y);
  }
}
