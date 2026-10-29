import { draftObject, draftString, LocalEditorDraftStore } from './editor-draft';
import { fromMessageInputValue, MESSAGE_ACTIONS, MESSAGE_KINDS, MESSAGE_SUBJECTS, type ManagedMessage, type MessageDraft, type MessagePendingWrite } from './messages';

export type MessageCompose = { id?: string; clientRequestId?: string; revision: number; status?: ManagedMessage['status']; timeLocked?: boolean; draft: MessageDraft };
export type MessageComposeDraft = { compose: MessageCompose; initialDraft: MessageDraft };
type DraftStorage = Pick<Storage, 'getItem' | 'setItem' | 'key' | 'length'>;
const uuid = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);

function parseFields(value: unknown): MessageDraft | null {
  if (!draftObject(value) || !MESSAGE_KINDS.includes(value.kind as MessageDraft['kind']) || !MESSAGE_ACTIONS.includes(value.action as MessageDraft['action']) || !MESSAGE_SUBJECTS.includes(value.subject as MessageDraft['subject']) || typeof value.pinned !== 'boolean' || value.publish !== false) return null;
  const fields = ['title', 'summary', 'body', 'modelId', 'replacementModelId', 'startsAt', 'endsAt'] as const;
  if (fields.some(field => !draftString(value[field]))) return null;
  return { kind: value.kind as MessageDraft['kind'], action: value.action as MessageDraft['action'], subject: value.subject as MessageDraft['subject'], pinned: value.pinned, publish: false, ...Object.fromEntries(fields.map(field => [field, value[field]])) } as MessageDraft;
}

/** Incomplete input is recoverable; saved content never restores a publish approval. */
export function parseMessageComposeDraft(value: unknown): MessageComposeDraft | null {
  if (!draftObject(value) || !draftObject(value.compose)) return null;
  const source = value.compose, draft = parseFields(source.draft), initialDraft = parseFields(value.initialDraft);
  if (!draft || !initialDraft || !Number.isSafeInteger(source.revision) || (source.revision as number) < 0) return null;
  if (source.id === undefined ? source.revision !== 0 || !uuid(source.clientRequestId) : !uuid(source.id) || (source.revision as number) < 1) return null;
  if (source.clientRequestId !== undefined && !uuid(source.clientRequestId) || source.status !== undefined && !['draft', 'published', 'archived'].includes(String(source.status)) || source.timeLocked !== undefined && typeof source.timeLocked !== 'boolean') return null;
  return { compose: { ...(source.id === undefined ? {} : { id: source.id as string }), ...(source.clientRequestId === undefined ? {} : { clientRequestId: source.clientRequestId as string }), revision: source.revision as number, ...(source.status === undefined ? {} : { status: source.status as ManagedMessage['status'] }), ...(source.timeLocked === undefined ? {} : { timeLocked: source.timeLocked as boolean }), draft }, initialDraft };
}

/** Reuse this tab's writer and RAM copy across SPA unmounts, including failed storage. */
export class MessageComposeDraftCache {
  private clients = new Map<string, LocalEditorDraftStore<MessageComposeDraft>>();
  constructor(private readonly storage?: DraftStorage | null) {}
  get(service: string, namespace: string) {
    const scope = [service, namespace, 'message-compose'];
    if (!service || !namespace) throw new Error('A verified service and message identity are required');
    const key = JSON.stringify(scope);
    let client = this.clients.get(key);
    if (!client) { client = new LocalEditorDraftStore(scope, parseMessageComposeDraft, this.storage); this.clients.set(key, client); }
    return client;
  }
  hasUnsaved() { return [...this.clients.values()].some(client => client.getSnapshot().value !== null && !client.getSnapshot().saved); }
  flush() { for (const client of this.clients.values()) client.flush(); }
  refresh(key: string | null) { for (const client of this.clients.values()) if (client.isStorageEvent(key)) client.refresh(); }
}

export function clearMessageComposeDraft(client: LocalEditorDraftStore<MessageComposeDraft> | null, expected: MessageComposeDraft | null) {
  if (client && expected && client.getSnapshot().value === expected) client.setValue(null);
}

/** Only the exact submitted input may be cleared after explicit original-result recovery. */
export function messageComposeDraftForWrite(value: MessageComposeDraft | null, pending: MessagePendingWrite) {
  if (!value || pending.kind !== 'create' && pending.kind !== 'update') return null;
  const fields = ['kind', 'title', 'summary', 'body', 'modelId', 'replacementModelId', 'subject', 'action', 'pinned', 'startsAt', 'endsAt', 'publish'] as const;
  const draft = { ...value.compose.draft, startsAt: fromMessageInputValue(value.compose.draft.startsAt), endsAt: fromMessageInputValue(value.compose.draft.endsAt) };
  const sameIdentity = pending.kind === 'create' ? value.compose.id === undefined && value.compose.clientRequestId === pending.clientRequestId : value.compose.id === pending.id;
  return sameIdentity && value.compose.revision === pending.expectedRevision && fields.every(field => draft[field] === pending.draft[field]) ? value : null;
}

const cache = new MessageComposeDraftCache();
export const messageComposeDraftStore = (namespace: string) => cache.get(location.origin, namespace);
if (typeof window !== 'undefined') {
  window.addEventListener('storage', event => cache.refresh(event.key));
  window.addEventListener('pagehide', () => cache.flush());
  // The page may currently be outside Messages while its latest draft is only in RAM.
  window.addEventListener('beforeunload', event => { if (cache.hasUnsaved()) { event.preventDefault(); event.returnValue = ''; } });
}
