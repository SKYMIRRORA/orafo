import {
  createArchiveImportIntent, forgetArchiveImportIntent, importProjectArchive, isDefinitiveArchiveImportRefusal,
  readArchiveImportIntent, rememberArchiveImportIntent, type ArchiveImportIntent, type ArchiveImportReceipt,
} from './project-archive-import';

export type ArchiveImportEntryState = {
  ready: boolean; pending: ArchiveImportIntent | null; receipt: ArchiveImportReceipt | null; cleanupWarning: boolean;
};

/** The dialog uses this exact entry for uploads; restoring metadata never uploads. */
export class ProjectArchiveImportEntry {
  private ready = false;
  private pending: ArchiveImportIntent | null = null;
  private receipt: ArchiveImportReceipt | null = null;
  private cleanupWarning = false;
  private owner: symbol | null = null;

  constructor(private readonly scopeKey: string) {}
  get state(): ArchiveImportEntryState {
    return { ready: this.ready, pending: this.pending ? { ...this.pending } : null, receipt: this.receipt ? { ...this.receipt } : null, cleanupWarning: this.cleanupWarning };
  }
  restore(): ArchiveImportEntryState {
    this.ready = false;
    this.pending = readArchiveImportIntent(this.scopeKey);
    this.ready = true;
    return this.state;
  }

  async submit(file: File, name: string, isCurrent: () => boolean, onChange: (state: ArchiveImportEntryState) => void): Promise<ArchiveImportReceipt | null> {
    if (this.owner || this.receipt || !isCurrent()) return null;
    if (!this.ready) throw new Error('请先核对原导入记录，没有开始新的导入。');
    const owner = Symbol('archive-import'); this.owner = owner;
    const changed = () => { if (isCurrent()) onChange(this.state); };
    const wasUnknown = this.pending !== null;
    try {
      const intent = this.pending ?? createArchiveImportIntent(file, name);
      try { rememberArchiveImportIntent(this.scopeKey, intent); }
      catch (error) {
        // A failed storage verification may still have written the original ID.
        // Read it back instead of creating a different intent on the next click.
        if (isCurrent()) { try { this.restore(); } catch { this.ready = false; } changed(); }
        throw error;
      }
      if (!isCurrent()) return null;
      this.pending = intent; changed();
      let receipt: ArchiveImportReceipt;
      try { receipt = await importProjectArchive(file, intent); }
      catch (error) {
        // A refusal of this retry cannot disprove an earlier unknown commit.
        if (isCurrent() && !wasUnknown && isDefinitiveArchiveImportRefusal(error)) {
          forgetArchiveImportIntent(this.scopeKey, intent);
          this.pending = null; changed();
        }
        throw error;
      }
      if (!isCurrent()) return null;
      this.receipt = receipt; this.pending = null;
      try { forgetArchiveImportIntent(this.scopeKey, intent); }
      catch { this.cleanupWarning = true; }
      changed();
      return receipt;
    } finally { if (this.owner === owner) this.owner = null; }
  }
}
