import { TEXT_ONLY_DRAFT, type ConversationDraftManifest } from '../conversation-draft-source';
import type { LocalConversationDraftStore, LocalDraftSnapshot, LocalDraftSubmission } from '../local-conversation-draft';
import { getSessionScope, onSessionScope } from '../session-scope';
import { disabledInputDraftSnapshot, inputDraftStatusLabel, type DraftProvenance, type InputDraftClient, type InputDraftSnapshot } from './input-draft';

/** A digest binds the complete ordered source manifest without truncating it to
 * the bounded server source-ref list. It is descriptive, never authorization. */
export async function draftProvenanceForManifest(manifest: ConversationDraftManifest | undefined): Promise<DraftProvenance> {
  if (!manifest) return { classification: 'unknown', sourceRefs: [] };
  if (manifest.kind === 'text-only' && !manifest.references.length && !manifest.attachments.length) return { classification: 'user_input', sourceRefs: [] };
  const bytes = new TextEncoder().encode(JSON.stringify(manifest));
  const digest = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)), byte => byte.toString(16).padStart(2, '0')).join('');
  return { classification: 'mixed', sourceRefs: [{ kind: 'conversation_manifest_v1', id: manifest.targetId ?? manifest.kind, revision: digest }] };
}

export type SyncedDraftServer = InputDraftSnapshot & { canEdit: boolean; refresh: () => Promise<void>; chooseLocal: () => void; chooseRemote: () => void };
export type SyncedDraftSnapshot = { snapshot: LocalDraftSnapshot; server: SyncedDraftServer };

/** The existing per-writer store owns editable text and submission receipts.
 * Server changes are imported explicitly or once into an empty input; ordinary
 * subscription updates never write back to the server. */
export class ConversationDraftSyncBridge {
  private listeners = new Set<() => void>();
  private stop: (() => void)[] = [];
  private active = false;
  private initialized = false;
  private sequence = 0;
  private metadataPending = false;
  private chosenRevision: string | null = null;
  private knownRevision: string | null = null;
  private metadataError: string | null = null;
  private readonly sessionGeneration = getSessionScope().generation;
  private readonly sessionIdentity = getSessionScope().identity;
  private snapshot: SyncedDraftSnapshot;
  constructor(readonly local: LocalConversationDraftStore, readonly remote: InputDraftClient | null, private readonly enabled: boolean, private readonly localOnly = false) { this.snapshot = this.build(); }
  get scope() { return this.local.scope; }
  getState = () => this.snapshot;
  getSnapshot = () => this.snapshot.snapshot;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => this.listeners.delete(listener); };
  activate = () => {
    this.active = true;
    if (!this.stop.length) {
      this.stop.push(this.local.subscribe(this.changed));
      if (this.remote) this.stop.push(this.remote.subscribe(this.changed));
      else if (this.localOnly) this.stop.push(onSessionScope(this.changed));
    }
    this.changed();
  };
  dispose = () => { this.active = false; this.sequence++; this.metadataPending = false; this.initialized = false; this.stop.splice(0).forEach(stop => stop()); };
  private remoteSnapshot() { return this.remote?.getSnapshot() ?? disabledInputDraftSnapshot; }
  private localSessionActive() {
    const current = getSessionScope();
    return this.enabled && current.phase === 'active' && current.generation === this.sessionGeneration && !!this.sessionIdentity && current.identity === this.sessionIdentity;
  }
  private hidden(server = this.remoteSnapshot()) {
    if (this.localOnly && !this.remote) return !this.localSessionActive();
    return !this.enabled || ['loading', 'disabled', 'restricted'].includes(server.status) || !this.initialized && server.status === 'error';
  }
  private conflict(server = this.remoteSnapshot()) {
    const local = this.local.getSnapshot();
    return !this.metadataPending && !!local.text && !!server.draft && server.draft.text !== local.text && server.text !== local.text && this.chosenRevision !== server.draft.revision && this.knownRevision !== server.draft.revision;
  }
  private build(): SyncedDraftSnapshot {
    if (this.localOnly && !this.remote && this.localSessionActive()) {
      const local = this.local.getSnapshot();
      // A verified local input is editable before its node exists remotely.
      // It grants neither a server-save receipt nor permission to submit work.
      return { snapshot: local, server: { ...disabledInputDraftSnapshot, text: local.text, status: local.saved ? 'local' : 'error', storageReady: local.saved, dirty: !!local.text, error: local.error, canEdit: true, canSubmit: false, refresh: this.refresh, chooseLocal: this.chooseLocal, chooseRemote: this.chooseRemote } };
    }
    const local = this.local.getSnapshot(), server = this.remoteSnapshot(), hidden = this.hidden(server), conflict = this.conflict(server);
    const canSubmit = !hidden && !conflict && !this.metadataPending && !this.metadataError && server.canSubmit;
    const error = this.metadataError || (!canSubmit ? server.error || (conflict ? '本机与服务器各有一份草稿，请明确选择后继续。' : this.metadataPending ? '正在核对草稿来源。' : inputDraftStatusLabel(server.status) || '正在核对当前账号和草稿来源。') : null);
    return {
      snapshot: hidden ? { text: '', saved: false, error, alternatives: [], sourceChanged: false } : { ...local, saved: local.saved && canSubmit, error: local.error || error },
      server: { ...server, canEdit: !hidden, canSubmit: !!canSubmit, ...(conflict ? { status: 'conflict' as const, conflict: server.draft } : {}), refresh: this.refresh, chooseLocal: this.chooseLocal, chooseRemote: this.chooseRemote },
    };
  }
  private publish() { this.snapshot = this.build(); this.listeners.forEach(listener => listener()); }
  private changed = () => {
    if (!this.active) return;
    const server = this.remoteSnapshot(), local = this.local.getSnapshot();
    if (server.draft && (local.text === server.draft.text || local.text === server.text)) this.knownRevision = server.draft.revision;
    if (!this.initialized && !this.hidden(server) && server.storageReady && server.canSubmit && (server.draft || !server.text || local.text)) {
      this.initialized = true;
      if (!local.text && server.draft?.text && (!server.dirty || server.text === server.draft.text)) {
        // Only a pure text input can prove that no attachment manifest was lost.
        const manifest = server.draft.classification === 'user_input' && !server.draft.sourceRefs.length ? TEXT_ONLY_DRAFT : undefined;
        this.local.importRemote(server.draft.text, manifest);
      } else if (local.text && !server.draft && !server.text) void this.mirror();
    }
    this.publish();
  };
  private async mirror(force = false) {
    if (!this.active || !this.remote || this.hidden() || !this.local.getSnapshot().saved) return;
    if (this.conflict() && !force) { this.publish(); return; }
    const seq = ++this.sequence, text = this.local.getSnapshot().text, manifest = this.local.getManifest();
    this.metadataPending = true; this.metadataError = null; this.publish();
    try {
      const provenance = await draftProvenanceForManifest(manifest);
      if (!this.active || seq !== this.sequence || this.hidden() || this.local.getSnapshot().text !== text || JSON.stringify(this.local.getManifest()) !== JSON.stringify(manifest)) return;
      this.metadataPending = false;
      this.remote.setText(text, provenance);
      if (force && this.remote.getSnapshot().conflict) this.remote.chooseLocal();
    } catch { if (seq === this.sequence) this.metadataError = '草稿来源摘要未能保存，请保留当前输入后重试。'; }
    finally { if (seq === this.sequence) { this.metadataPending = false; this.publish(); } }
  }
  private assertReady() { if (!this.active || !this.build().server.canSubmit) throw new Error('草稿或账号状态尚待核对，原输入已保留，请先处理提示。'); }
  setText = (text: string) => { if (!this.active || this.hidden()) return; this.local.setText(text); void this.mirror(); };
  flush = () => { if (!this.active || this.hidden()) return; this.local.flush(); };
  restore = (id: string) => { if (!this.active || this.hidden()) return; const choice = this.local.getSnapshot().alternatives.find(value => value.id === id); if (!choice) { this.local.refreshAlternatives(); return; } this.local.restore(id); if (this.local.getSnapshot().saved && this.local.getSnapshot().text === choice.text) void this.mirror(true); };
  confirmSources = () => { if (!this.active || this.hidden()) return; this.local.confirmSources(); if (this.local.getSnapshot().saved) void this.mirror(); };
  captureSubmission = (text: string): LocalDraftSubmission => { this.assertReady(); return this.local.captureSubmission(text); };
  assertSubmissionSources = (receipt: LocalDraftSubmission) => { this.assertReady(); this.local.assertSubmissionSources(receipt); };
  copyToThread = (threadId: string) => { this.assertReady(); this.local.copyToThread(threadId); };
  private sameSession() {
    const current = getSessionScope();
    return this.enabled && current.generation === this.sessionGeneration && current.phase === 'active' && !!this.remote && current.identity === `${this.remote.scope.workspaceId}:${this.remote.scope.actorId}`;
  }
  clearAccepted = (receipt: LocalDraftSubmission) => {
    // A first-message ACK can arrive after the new thread unmounted its input.
    // Its exact local revision may still be consumed within the original login.
    if (!this.sameSession()) return;
    this.local.clearAccepted(receipt);
    if (this.local.getSnapshot().saved && !this.local.getSnapshot().text) void this.clearServerAccepted(receipt);
  };
  private async clearServerAccepted(receipt: LocalDraftSubmission) {
    const provenance = await draftProvenanceForManifest(receipt.manifest).catch(() => null);
    if (!provenance || !this.sameSession() || this.local.getSnapshot().text || !this.remote) return;
    if (this.active) {
      if (this.remote.hasExactInput(receipt.text, provenance)) this.remote.setText('', provenance);
      return;
    }
    const original = this.remote.readCompanion(); original.activate();
    try {
      await original.initialize();
      if (!this.sameSession() || this.local.getSnapshot().text || !original.hasExactInput(receipt.text, provenance)) return;
      original.setText('', provenance); await original.flush();
    } finally { original.dispose(); }
  }
  chooseLocal = () => { if (!this.active || this.hidden()) return; this.chosenRevision = this.remoteSnapshot().draft?.revision ?? null; void this.mirror(true); };
  chooseRemote = () => {
    if (!this.active || this.hidden()) return;
    const remote = this.remoteSnapshot(), draft = remote.conflict ?? remote.draft;
    if (!draft) return;
    const manifest = draft.classification === 'user_input' && !draft.sourceRefs.length ? TEXT_ONLY_DRAFT : undefined;
    if (!this.local.importRemote(draft.text, manifest)) return;
    this.sequence++; this.metadataPending = false; this.metadataError = null; this.chosenRevision = draft.revision;
    if (remote.conflict) this.remote?.chooseRemote();
    this.publish();
  };
  refresh = async () => { if (this.active) { this.local.refreshAlternatives(); await this.remote?.refresh(); } };
  refreshAlternatives = () => { if (this.active && !this.hidden()) this.local.refreshAlternatives(); };
  getManifest = () => this.enabled ? this.local.getManifest() : undefined;
  isStorageEvent = (key: string | null) => this.enabled && this.local.isStorageEvent(key);
}
