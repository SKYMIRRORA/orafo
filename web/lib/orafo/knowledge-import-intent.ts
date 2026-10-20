import { validateKnowledgeInput, type MemeImport } from './knowledge';

export type KnowledgeIntentStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
type ImportIntent = { version: 1; namespace: string; content: MemeImport };

const contentKeys = new Set(['id', 'title', 'summary', 'observedAt', 'expiresAt', 'tags', 'mechanism', 'characters', 'uses', 'pitfalls', 'sources']);
const sourceKeys = new Set(['title', 'url', 'publishedAt']);
const isObject = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);

function validContent(value: unknown): value is MemeImport {
 if (!isObject(value) || Object.keys(value).some(key => !contentKeys.has(key))) return false;
 if (typeof value.id !== 'string' || !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value.id)) return false;
 if (['title', 'summary', 'observedAt', 'expiresAt', 'mechanism'].some(key => typeof value[key] !== 'string')) return false;
 if (['tags', 'characters', 'uses', 'pitfalls'].some(key => !Array.isArray(value[key]) || value[key].some((entry: unknown) => typeof entry !== 'string'))) return false;
 if (!Array.isArray(value.sources) || value.sources.some(source => !isObject(source) || Object.keys(source).some(key => !sourceKeys.has(key)) || typeof source.title !== 'string' || typeof source.url !== 'string' || source.publishedAt !== undefined && (typeof source.publishedAt !== 'string' || !Number.isFinite(Date.parse(source.publishedAt))))) return false;
 return validateKnowledgeInput(value as MemeImport) === null;
}

/** Saves only an unconfirmed import request, scoped to this workspace and user. Never sends it. */
export function createKnowledgeImportIntents(namespace: string, storage: KnowledgeIntentStorage | null) {
 const key = `orafo.knowledge.import.v1:${encodeURIComponent(namespace)}`;
 const discard = () => { try { storage?.removeItem(key); } catch { /* A failed removal cannot trigger a network retry. */ } };
 return {
  read(): MemeImport | null {
   if (!namespace || !storage) return null;
   try {
    const raw = storage.getItem(key);
    if (raw === null) return null;
    if (raw.length > 80_000) { discard(); return null; }
    const value: unknown = JSON.parse(raw);
    if (!isObject(value) || value.version !== 1 || value.namespace !== namespace || !validContent(value.content)) { discard(); return null; }
    return value.content;
   } catch { discard(); return null; }
  },
  save(content: MemeImport): boolean {
   if (!namespace || !storage || !validContent(content)) return false;
   try {
    const value: ImportIntent = { version: 1, namespace, content };
    const raw = JSON.stringify(value);
    storage.setItem(key, raw);
    return storage.getItem(key) === raw;
   } catch { return false; }
  },
  clear(id: string) {
   const pending = this.read();
   if (pending?.id === id) discard();
  },
 };
}

export function knowledgeImportSessionStorage(): KnowledgeIntentStorage | null {
 try { return typeof window === 'undefined' ? null : window.sessionStorage; }
 catch { return null; }
}
