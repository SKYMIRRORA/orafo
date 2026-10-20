# G06 bounded backend implementation notes — v1

Parent: combined BE729 manifest `6703812c48c887c5d02beaa8853c7a8ebc5d4fc85f559aa77cd5b46259462859`.
Contract: `contract-draft-v1.md`, SHA `3d1fa80916b9624e0b654f954d1eb28d121a288dd35896c417a7b7f01fc7e174`.
Candidate: independent WORK `.local/backend-work-context-compaction-20261005-v1`; 738 files, 20 owned deltas. This document does not authorize deployment or claim whole G06/product completion.

## Available entry and recovery

A new ordinary text multi-step Run may opt in on the existing `POST /runtime/runs` with stable original Run/Session/project/branch IDs and:

```json
{"contextPolicy":{"schemaVersion":1,"algorithm":"context-extractive-v1"}}
```

The ordinary request still supplies its existing goal, mode, budget, target and optional prompt. All six budget fields are explicit in the opted-in wire. The policy is immutable; it cannot be added to an existing Run by replay. Frozen Prompt/Skill invocation, Film, Story, proposal, reference image, image editing, speech, video and assembly paths are excluded. No existing Run gains a tool or permission implicitly. No separate compaction POST or scheduler was added.

The worker enters compaction only after reconciling an existing Attempt, retained response spool, provider retrieval ticket or unknown result. An unknown operation is not resent. The next provider operation retains the existing Run and normal step operation ID. Explicit resume uses the original Runtime input mechanism. A resume input becomes a new applied-input boundary, so a new projection may be required while the old immutable record remains preserved.

Inspection is read-only:

- `GET /runtime/runs/{runID}/context-snapshots/{snapshotID}?projectId=...&branchId=...`
- `GET /runtime/runs/{runID}/context-snapshots/{snapshotID}/resources/{resourceID}?projectId=...&branchId=...&cursor=0`
- The newly opted-in Run may call `context.resource.read` with the same snapshot/resource identity and a Unicode codepoint cursor. Pages contain at most 2048 codepoints and do not re-execute a tool.

Record IDs/digests appear in the actual Attempt render and `context.*` events. Inspection omits any provider-private protocol continuation fields. Its `digest` binds the internal immutable record and is not a claim that rehashing a redacted inspection JSON produces the same digest. Resources expose only the completed tool reply, never hidden model reasoning.

## What is reduced

The deterministic adapter removes explainability/retrieval bookkeeping from old canonical version-1 `memory.search` replies while retaining every selected memory value and its immutable retrieval pin; the complete original reply remains a scoped, hashed resource. An unknown version, unknown JSON field, malformed reply, free prose or opaque continuation is left unchanged. Exact repeated full `skill.load` definitions may refer to an earlier identical complete definition that remains in the same request. A first definition, its instructions and examples are not summarized. Already paged content stays verbatim to avoid reference chains.

The newest two successful steps, all assistant free text, tool call/reply pairing, original user goal, current goal and exact applied/superseded/rejected input receipts remain available. The input frame distinguishes receipt history from current authority; it does not invent a decision to withdraw individual constraints. Original Attempts and tool results are not rewritten. The projection is derived context, not authored canon, creative memory, adoption or human review.

Version 1 fixes an application ceiling of 96000 serialized message bytes and 24000 estimated tokens including the original output reserve plus 2048 tool reserve. The estimator is explicitly `unicode-runes-div3-v1`, not a provider tokenizer guarantee. Above the 80% trigger, publication requires both strict byte reduction and strict estimated-token reduction, valid tool pairs, unchanged source/input fences and values below both safe limits. At most eight distinct records are retained per Run, including blocked/no-gain records. Exact repeated source identity reuses its durable outcome. Computation/storage is limited by a two-second context deadline and the original Run deadline. No gain or an unsafe projection stops advancement with an inspectable reason, retaining the original data.

## Admission, privacy and G05 interaction

Publication and final PrepareAttempt re-read actual scope, original actor/project permissions, plan/control state, exact source hashes and applied inputs. The final request must retain the original operation ID, text modality, tool allow-list, output budget, count and exact projected messages. Material inputs are fenced even when they do not increment planRevision. The original `run.accepted` goal is pinned and retained after a later steer.

Project permission locks precede the memory-project lock, which precedes the Run lock. G05 current and historical retrieval pins, full record hashes, source revisions, memory IDs and memory source mappings are checked before publication and again before dispatch. The projection cannot hide a stale historical pin. Forgetting clears related snapshots and their resource references in the same transaction before retrieval payload cleanup; only minimal identity/hash metadata remains. It also retains G05's clearing of affected historical Attempts/compiled payloads/spools and leaves already adopted assets intact. Missing or forgotten sources cannot be reconstructed from a snapshot. Resource reads re-check current visibility and forgetting after reading the original reply.

## Evidence boundaries and remaining work

Tests use isolated PostgreSQL and Temporal plus an explicit local HTTP mock. Synthetic prior history is labeled as such; it uses real persisted retrievals and settled receipt rows. The Temporal test injects a failure after durable snapshot publication, then actually stops/restarts the worker and resumes the same Run/step. This is not a live-model quality claim. No calls were made to private API 8811, any formal service, browser, or real provider.

Still deferred: model-generated semantic summaries and quality evaluation, arbitrary dialogue compression, bounded summarizer retries, full Session/checkpoint forks, frontend inspection/recovery UI, broader task types, comprehensive creative decision/rejected-direction management, and a claim that every original specification G06 behavior is complete.
