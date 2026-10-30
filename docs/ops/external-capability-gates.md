# External capability gates（MiniMax / MuseTalk / shared deploy）

In-repo honesty only. **Do not** treat these as shipped integrations.

| Capability | Gate id | Available in-repo | Real blocker |
| --- | --- | --- | --- |
| Paid MiniMax path | `minimax-paid` | always `false` | Paid credentials / provider contract — no secrets in repo |
| MuseTalk lipsync GPU | `musetalk-gpu` | always `false` until host+weights | GPU host + model weights; UGC lipsync already surfaces server `available`/`reason` |
| Shared deploy | `shared-deploy` | always `false` | Ops env secrets + shared host provisioning outside this batch |

Code: `web/lib/orafo/external-capability-gates.ts`.

Related:
- MuseTalk process is Linux media path; see `docs/ops/linux-only-capability-matrix.md`.
- UGC lipsync form shows engine readiness from `/runtime` capabilities; client footnote cites the MuseTalk gate when unavailable.
- Drama unfinished task types: `docs/ops/drama-first-batch-remaining-stubs.md` (not MiniMax).

Standing rule: never flip `available: true` without real keys/GPU/shared infra evidence opened this turn.

UI entry points citing these gates (2026-10-30f):
- MuseTalk: `ugc-lipsync-form.tsx` (engine unavailable footnote) + `creative-tools.tsx` (directory note + selected heading)
- MiniMax paid: `model-management.tsx` desk lead note
- Shared deploy: `developer-center.tsx` overview + `platform-console.tsx` Ops backup article

