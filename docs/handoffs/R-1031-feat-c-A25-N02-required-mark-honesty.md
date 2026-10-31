# R-1031 feat-c A25-N02 — 必填标记对应既定本地约束

## Slice
- Ticket: A25-N02
- Branch: feat-c/honesty-empty-error-20261030
- Consumer: knowledge-library MemeImportForm `#knowledge` import/edit

## Fix
- Added `web/lib/orafo/knowledge-import-required-honesty.ts`
  - `knowledgeImportEmptyGate` — always / never / verified-only from existing validators
  - `knowledgeImportRequiredMark` — mark true only when empty would already be rejected
- Wired `web/components/knowledge-library.tsx` MemeImportForm:
  - `required` no longer hard-coded; follows empty gates
  - summary never required (validateKnowledgeInput does not empty-reject)
  - mechanism/uses/pitfalls required only on verified intent (existing verified empty gate)
  - title/source/dates remain always required
- Did NOT change validateKnowledgeInput or verified gate; did NOT add/loosen validation

## Tests
`cd web && npx vitest run lib/orafo/knowledge-import-required-honesty.test.ts` → 7 passed

## Out of slice / PARK
- Creation/config/execution params: banned; leave
- Response-structure / param evidence / creative-dispatch: not this ticket
- WO-10 PARK KEEP; MIME Music2 / runCount-as-任务数 PARK KEEP
- No push / no PR
