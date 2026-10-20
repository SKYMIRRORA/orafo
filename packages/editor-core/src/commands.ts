import type { Actor, CommandEnvelope, CommandPayloads, JsonValue, Project, Scope } from './domain.ts';

export interface CommandInput<T extends keyof CommandPayloads> {
  project: Pick<Project, 'id' | 'workspaceId' | 'branchId'>; actor: Actor; type: T; payload: CommandPayloads[T];
  scope: Scope; expectedRevisions?: Record<string, number>; commandId?: string; correlationId?: string; causationId?: string;
}
/** The server derives effective identity/authorization. Client scope only states requested targets. */
export function createCommand<T extends keyof CommandPayloads>(input: CommandInput<T>): CommandEnvelope<T> {
  const commandId = input.commandId ?? crypto.randomUUID();
  if (!input.project.id || !input.project.workspaceId || !input.project.branchId || !input.actor.id) throw new Error('Missing command context');
  for (const revision of Object.values(input.expectedRevisions ?? {})) if (!Number.isSafeInteger(revision) || revision < 0) throw new Error('Invalid expected revision');
  return structuredClone({ commandId, type: input.type, schemaVersion: 1, workspaceId: input.project.workspaceId,
    projectId: input.project.id, branchId: input.project.branchId, actor: input.actor, scope: input.scope,
    expectedRevisions: input.expectedRevisions ?? {}, payload: input.payload, correlationId: input.correlationId ?? commandId,
    ...(input.causationId ? { causationId: input.causationId } : {}) });
}
export interface FieldChange { objectId: string; path: readonly string[]; before: JsonValue | undefined; after: JsonValue | undefined }
export interface FieldConflict extends FieldChange { current: JsonValue | undefined }
function equals(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true;
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object') return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const ak = Object.keys(a); const bk = Object.keys(b);
  return ak.length === bk.length && ak.every(key => Object.hasOwn(b, key) && equals((a as Record<string, unknown>)[key], (b as Record<string, unknown>)[key]));
}
function readPath(object: unknown, path: readonly string[]): JsonValue | undefined {
  let value: unknown = object;
  for (const key of path) { if (!value || typeof value !== 'object') return undefined; value = (value as Record<string, unknown>)[key]; }
  return value as JsonValue | undefined;
}
/** A three-way check only compares touched fields. Arriving candidates are never rolled back. */
export function inspectChanges(changes: readonly FieldChange[], currentObjects: Readonly<Record<string, unknown>>, direction: 'apply' | 'undo' = 'apply'): { safe: FieldChange[]; conflicts: FieldConflict[] } {
  const safe: FieldChange[] = []; const conflicts: FieldConflict[] = [];
  for (const change of changes) {
    const current = readPath(currentObjects[change.objectId], change.path);
    const expected = direction === 'undo' ? change.after : change.before;
    if (!Object.hasOwn(currentObjects, change.objectId) || !equals(current, expected)) conflicts.push({ ...change, current });
    else safe.push(direction === 'undo' ? { ...change, before: change.after, after: change.before } : { ...change });
  }
  return { safe, conflicts };
}
export type SyncStatus = 'local-saved' | 'syncing' | 'synced' | 'offline' | 'conflict' | 'failed';
export interface PendingOperation { command: CommandEnvelope; status: 'pending' | 'sending' | 'conflict'; queuedAt: string }
export interface QueuePersistence { load(): Promise<PendingOperation[]>; save(operations: readonly PendingOperation[]): Promise<void> }
/** Commands retain the same ID across refresh/retry, permitting server-side idempotence. */
export class CommandQueue {
  private operations: PendingOperation[] = [];
  private flushPromise: Promise<void> | null = null;
  private readonly persistence: QueuePersistence;
  constructor(persistence: QueuePersistence) { this.persistence = persistence; }
  async restore(): Promise<void> { this.operations = (await this.persistence.load()).map(op => ({ ...op, status: op.status === 'sending' ? 'pending' : op.status })); }
  snapshot(): readonly PendingOperation[] { return structuredClone(this.operations); }
  async enqueue(command: CommandEnvelope): Promise<void> {
    if (this.operations.some(op => op.command.commandId === command.commandId)) return;
    this.operations.push({ command: structuredClone(command), status: 'pending', queuedAt: new Date().toISOString() });
    await this.persistence.save(this.operations);
  }
  async acknowledge(commandId: string): Promise<void> {
    this.operations = this.operations.filter(op => op.command.commandId !== commandId);
    await this.persistence.save(this.operations);
  }
  async discard(commandId: string): Promise<void> { await this.acknowledge(commandId); }
  flush(send: (command: CommandEnvelope) => Promise<'accepted' | 'conflict'>): Promise<void> {
    if (this.flushPromise) return this.flushPromise;
    this.flushPromise = this.flushOnce(send).finally(() => { this.flushPromise = null; });
    return this.flushPromise;
  }
  private async flushOnce(send: (command: CommandEnvelope) => Promise<'accepted' | 'conflict'>): Promise<void> {
    for (const op of [...this.operations]) {
      if (op.status === 'conflict') break; // Later operations may depend on this edit.
      op.status = 'sending'; await this.persistence.save(this.operations);
      try {
        const result = await send(op.command);
        if (result === 'conflict') { op.status = 'conflict'; await this.persistence.save(this.operations); break; }
        await this.acknowledge(op.command.commandId);
      } catch (error) { op.status = 'pending'; await this.persistence.save(this.operations); throw error; }
    }
  }
}
