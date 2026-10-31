# R-1031 Track B A27-N03 - verbatim char fidelity

## Ticket
A27-N03 — 字符被改写后不仍称“逐字不改”(after A26-N03 tip `60cd03f45`)

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `60cd03f45`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**Script assistant unselected-chapter guard + goal contract** — `web/lib/orafo/script-assistant.ts`  
Same object+version full Markdown manuscript (`project.script.prompt`); goal previously promised **其他章节逐字保留** while `protectUnselectedSections` compares via `documentSegments` (split on `\r?\n`, rejoin with `\n`, `.trim()` segment edges) — a character-replacing path, not raw 逐字.

### Evidence leak (pre-edit)
1. `buildGoal` told the model: unselected chapters must be kept **逐字**.
2. Guard acceptance used transformed segment text, so **CRLF→LF-only** (and segment-edge whitespace) edits in unselected chapters could pass while selected section changed.
3. Ordinary “原文” labels elsewhere were insufficient for entry; this surface had an explicit 逐字 contract + comparable full string + transform path.

## Thin slice
- Narrow goal copy: **其他未选章节须与当前稿按既有章节切分核对一致** (no 逐字 claim).
- Comment on `protectUnselectedSections` documenting that the chapter-split channel is not raw character-verbatim.
- Did **not** invent a new fidelity level, rewrite the parser, or switch the guard to byte/scalar identity.
- Vitest: goal omits 逐字; CRLF-only unselected rewrite still accepted under established split rules.

## Scope done
- Goal honesty + guard comment + vitest above.
- Handoff.

## Not done / PARK
- **A23-N02 residual PARK KEEP:** `formatCreativeAssetDuration` tiny-positive / `formatStorage` small-positive — untouched.
- Emotion-comparison display-LF + disclosed help: already honest; not rewritten.
- Novel-source BOM/CRLF→LF with 逐字 on **规范化全文**: disclosed; not rewritten.
- Creation-skills existing-title exact `!==`; NFKC only for new-name dupes — not this full-text 逐字 contract.
- MarkdownViewer unmodified copy path — already honest; plain “原文” button alone not in scope.
- Did **not** harden `documentSegments` to raw character identity (would invent stricter fidelity / change accept behavior).
- payment / G-04 / Decision / GPU / harness / face untouched.
- No push / PR.

## Files
- `web/lib/orafo/script-assistant.ts`
- `web/lib/orafo/script-assistant.test.ts`
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/script-assistant.test.ts
```
**73 passed** (1 file; prior suite + 1 CRLF/goal honesty case; goal assertion updated).

## AC one-liner
同对象同版本剧本助手全文稿：未选章节经既有章节切分通道核对后，goal 不再称“逐字保留”；字符被切分规则改写时只承诺切分一致。

## Bans respected
No user-original rewrite; no new parser; no byte-identity promise; no new fidelity levels; normal rich-text/HTML/CSS/undocumented-normalize invent excluded; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; no push/PR; local commit only; staged own files only.
