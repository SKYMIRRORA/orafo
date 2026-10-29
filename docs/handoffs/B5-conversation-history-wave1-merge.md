# B5 — conversation-history-wave1 merge note

Date: 2026-10-29 (Asia/Singapore)

Inspected `origin/codex/conversation-history-wave1` against `master`.

## Taken (safe)

- Cherry-picked only `backend/internal/harness/node_conversation_adversarial_test.go`
  late-settled receipt fence (`AGENT_RECEIPT_CONFLICT` on repeated finalize +
  public ExecuteStep blocked after target removal). Verified with
  `go test ./internal/harness -run TestNodeConversationLateSettledResultSurvivesTargetRemoval`.

## Skipped (unsafe / fights mainline churn)

- Full branch merge: wave1 tip is docs/.wolf/AGENTS/feature-progress heavy and
  already behind current master SSE/trajectory/creative-team mainline (G1/G2).
- Cache-core handoff prose and design snapshot rewrites from the branch.
- No web/ deltas remained unique vs master for this slice.

Do not force-merge the branch onto master; reopen only if a concrete code delta
is still missing after re-diff.
