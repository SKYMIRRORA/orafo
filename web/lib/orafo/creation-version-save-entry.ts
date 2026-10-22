import { isDefinitiveCreationRefusal, prepareCreationVersionSave, saveCreationVersion, type CreationVersion, type SaveCreationVersion } from './creation-process';
import type { Snapshot } from './types';

export type CreationVersionSaveOptions = { retryRefusedEdits?: boolean };
export type CreationVersionSaveState = { pendingSave: SaveCreationVersion | null; retryRefusedEdits: boolean };

/** One mounted project/branch entry. Only an explicit save click calls this controller. */
export class CreationVersionSaveEntry {
  private pendingSave: SaveCreationVersion | null = null;
  private retryRefusedEdits = false;
  private inFlight: symbol | null = null;

  constructor(private readonly projectId: string, private readonly branchId: string) {}

  get state(): CreationVersionSaveState { return { pendingSave: this.pendingSave, retryRefusedEdits: this.retryRefusedEdits }; }

  async save({ name, onSave, isCurrent, onChange }: {
    name: string; onSave: (options?: CreationVersionSaveOptions) => Promise<Snapshot>;
    isCurrent: () => boolean; onChange: (state: CreationVersionSaveState) => void;
  }): Promise<CreationVersion | null> {
    if (this.inFlight || !isCurrent()) return null;
    const owner = Symbol('version-save'); this.inFlight = owner;
    const changed = () => { if (isCurrent()) onChange(this.state); };
    try {
      // Unknown version POSTs keep their exact request and never repeat preflight.
      const request = this.pendingSave ?? await prepareCreationVersionSave(this.projectId, this.branchId, name, crypto.randomUUID(), async () => {
        const retry = this.retryRefusedEdits;
        this.retryRefusedEdits = false; changed();
        try { return retry ? await onSave({ retryRefusedEdits: true }) : await onSave(); }
        catch (error) {
          if (isCurrent()) { this.retryRefusedEdits = true; changed(); }
          throw error;
        }
      }, isCurrent);
      if (!isCurrent()) return null;
      this.pendingSave = request; changed();
      let version: CreationVersion;
      try { version = await saveCreationVersion(this.projectId, request); }
      catch (error) {
        if (isCurrent() && isDefinitiveCreationRefusal(error)) { this.pendingSave = null; changed(); }
        throw error;
      }
      if (!isCurrent()) return null;
      this.pendingSave = null; this.retryRefusedEdits = false; changed();
      return version;
    } finally {
      if (this.inFlight === owner) this.inFlight = null;
    }
  }
}
