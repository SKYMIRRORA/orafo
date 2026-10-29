import type { Mode } from '@/lib/studio';
import { draftObject, draftString } from './editor-draft';
export type DraftImageLink = { id: string } | { path: string } | { missing: true };
export type HomeCreationDraft = { mode: Mode; prompt: string; newOpen: boolean; draftMode: Mode; title: string; text: string; style: string; ratio: string; cover: DraftImageLink | null; reference: { id: string; name: string; category: string; image: DraftImageLink } | null };
const modes = ['agent', 'image', 'video', 'audio'];
export function isDraftResumeRoute(hash: string) { return /^#(?:home|projects|tools(?:\/[a-z0-9-]+)?|editor\/[a-f0-9-]{36})$/i.test(hash); }
export function draftImageLink(image: string, id?: string): DraftImageLink | null { if (!image) return null; if (id && /^[a-f\d-]{36}$/i.test(id)) return { id }; if (/^\/images\/[\w./-]+$/.test(image) && !image.includes('..')) return { path: image }; return { missing: true }; }
export function parseDraftImageLink(value: unknown): DraftImageLink | null {
  if (!draftObject(value)) return null;
  if (typeof value.id === 'string' && /^[a-f\d-]{36}$/i.test(value.id)) return { id: value.id };
  if (typeof value.path === 'string' && /^\/images\/[\w./-]+$/.test(value.path) && !value.path.includes('..')) return { path: value.path };
  return value.missing === true ? { missing: true } : null;
}
export function parseHomeCreationDraft(value: unknown): HomeCreationDraft | null {
  if (!draftObject(value) || !modes.includes(String(value.mode)) || !modes.includes(String(value.draftMode)) || !draftString(value.prompt, 4000) || typeof value.newOpen !== 'boolean' || !draftString(value.title, 60) || !draftString(value.text, 4000) || !draftString(value.style, 80) || !draftString(value.ratio, 20)) return null;
  const cover = value.cover === null ? null : parseDraftImageLink(value.cover); if (value.cover !== null && !cover) return null;
  let reference: HomeCreationDraft['reference'] = null;
  if (value.reference !== null) { const row = value.reference; if (!draftObject(row) || !draftString(row.id, 100) || !draftString(row.name, 255) || !draftString(row.category, 100)) return null; const image = parseDraftImageLink(row.image); if (!image) return null; reference = { id: row.id, name: row.name, category: row.category, image }; }
  return { mode: value.mode as Mode, draftMode: value.draftMode as Mode, prompt: value.prompt, newOpen: value.newOpen, title: value.title, text: value.text, style: value.style, ratio: value.ratio, cover, reference };
}
