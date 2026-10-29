import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { TEXT_ONLY_DRAFT, type ConversationDraftManifest } from '../conversation-draft-source';
import { conversationDraftScopeKey, type ConversationDraftScope } from '../local-conversation-draft';
import { useLocalConversationDraft } from '../use-local-conversation-draft';
import { cacheScopeNamespace } from './scope';
import { type InputDraftTarget } from './input-draft';
import { useCacheScope, usePersistentInputDraft } from './use-input-draft';
import { ConversationDraftSyncBridge } from './conversation-draft-sync';
import { getSessionScope } from '../session-scope';

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
export function syncedDraftTarget(scope: ConversationDraftScope, manifest?: ConversationDraftManifest): InputDraftTarget | null {
  if (scope.threadId !== 'new' && !UUID.test(scope.threadId)) return null;
  const thread = UUID.test(scope.threadId) ? { threadId: scope.threadId } : {};
  if (scope.surface === 'personal') return { kind: 'personal', ...thread, ...(scope.projectId && scope.branchId ? { projectId: scope.projectId, branchId: scope.branchId } : {}) };
  if (!scope.projectId || !scope.branchId || !scope.targetId || ![scope.projectId, scope.branchId, scope.targetId].every(id => UUID.test(id))) return null;
  if (manifest && (manifest.targetId !== scope.targetId || manifest.targetAvailable !== true)) return null;
  return { kind: 'node', projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, ...thread };
}

/** Keep mainline's per-writer, source-review and exact ACK behavior while adding
 * the verified private server draft as a second storage tier. */
export function useSyncedConversationDraft(scope: ConversationDraftScope, manifest: ConversationDraftManifest = TEXT_ONLY_DRAFT) {
  const verified = useCacheScope(), enabled = !!verified && scope.namespace === cacheScopeNamespace(verified);
  const local = useLocalConversationDraft(scope, manifest, enabled);
  const basis = enabled ? syncedDraftTarget(scope) : null;
  const target = enabled ? syncedDraftTarget(scope, manifest) : null;
  const localOnly = !!basis && basis.kind === 'node' && manifest.kind === 'node' && manifest.targetId === scope.targetId && manifest.targetAvailable === false;
  const server = usePersistentInputDraft(target);
  const key = conversationDraftScopeKey(scope), generation = getSessionScope().generation;
  const bridge = useMemo(() => new ConversationDraftSyncBridge(local.client, server.client, enabled, localOnly), [local.client, server.client, enabled, localOnly, key, generation]);
  const state = useSyncExternalStore(bridge.subscribe, bridge.getState, bridge.getState);
  useEffect(() => { bridge.activate(); return () => bridge.dispose(); }, [bridge]);
  return { client: bridge, snapshot: state.snapshot, server: state.server };
}
