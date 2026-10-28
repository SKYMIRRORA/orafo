import { z } from 'zod';
import type { AuthoringDocument } from './account-authoring';

const text = (max: number) => z.string().max(max);
const skill = z.object({ id: z.string().uuid(), name: text(120), instruction: text(65536) }).strict();
const plugin = z.object({ id: z.string().uuid(), name: text(120), version: text(64), toolId: text(80), instructions: text(16384) }).strict();
const documentSchema = z.object({ revision: z.number().int().nonnegative(), preferences: z.object({
  theme: z.enum(['dark', 'light']), watermark: z.object({ enabled: z.boolean(), text: text(300), position: z.enum(['bottom-right', 'bottom-left']), opacity: z.number().min(0.1).max(1) }).strict(),
  projectBudgets: z.record(z.string().uuid(), z.object({ enabled: z.boolean(), threshold: z.number().int().min(1).max(1e9) }).strict()).refine(value => Object.keys(value).length <= 100).optional(),
}).strict(), skills: z.array(skill).max(20), plugins: z.array(plugin).max(20) }).strict();
export const pendingAuthoringSchema = z.object({ expectedRevision: z.number().int().nonnegative(), digest: z.string().regex(/^[a-f0-9]{64}$/) }).strict();
export type PendingAuthoringSave = z.infer<typeof pendingAuthoringSchema>;
export type AuthoringComposer = { name: string; instruction: string; version: string; toolId: string };
export type PersonalToolsDraft = { schemaVersion: 1; document: AuthoringDocument; pending: PendingAuthoringSave | null; composer: AuthoringComposer };
const draftSchema = z.object({ schemaVersion: z.literal(1), document: documentSchema, pending: pendingAuthoringSchema.nullable(), composer: z.object({ name: text(200), instruction: text(65536), version: text(200), toolId: text(200) }).strict() }).strict();
/** Whitelisted authoring input only. Credentials and redemption codes cannot enter this store. */
export function parsePersonalToolsDraft(value: unknown): PersonalToolsDraft | null {
  const parsed = draftSchema.safeParse(value); return parsed.success ? parsed.data : null;
}
export const authoringDocumentValue = (doc: AuthoringDocument) => JSON.stringify({ preferences: doc.preferences, skills: doc.skills, plugins: doc.plugins }, (_key, value) => value && typeof value === 'object' && !Array.isArray(value) ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)) : value);
export async function authoringDocumentDigest(doc: AuthoringDocument) {
  return [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(authoringDocumentValue(doc))))].map(n => n.toString(16).padStart(2, '0')).join('');
}
/** An ACK advances only the known server revision; later local edits retain their full body. */
export function acknowledgeAuthoring(working: AuthoringDocument, confirmed: AuthoringDocument): AuthoringDocument {
  return { ...working, revision: confirmed.revision };
}
