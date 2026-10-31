# R-1031 Track B A25-N06 - read link new-page hint

## Ticket
A25-N06 - reading links with explicit new-tab/window hints must open a new browsing context on primary activation (external load success out of scope)

## Verdict
**CLEAR-by-inventory** (docs-only; no product code change)

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `bf9a9293f`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**Help center - online / Apifox reading links** - `web/components/help-center.tsx`
Ordinary reading consumer (help/docs). Preferred over inventing URLs or changing download/provenance/cross-browser restore.

### Established contract (pre-existing; unchanged)
| Surface | Declared hint | Primary activation |
| --- | --- | --- |
| Tab strip online-docs link (when `siteUrl`) | label + `ExternalLink` icon; docs README + getting-started say configured external links open in a new tab | `<a href={siteUrl} target="_blank" rel="noopener noreferrer">` |
| Article Apifox reading link (when `articleUrl`) | same label + icon; same docs | `<a href={articleUrl} target="_blank" rel="noopener noreferrer" className="help-online-link">` |
| In-article Markdown external `<a>` | design: all non-`#` safe URLs open new window | `MarkdownContent` renders `target="_blank" rel="noopener noreferrer"` |

Primary click / Enter on those anchors opens a **new browsing context** via `target=_blank`. External load success is out of scope (ticket).

### Evidence: no hint-says-new / same-tab leak
1. Help-center lines ~240 and ~250: both online links already carry `target="_blank"` + `rel="noopener noreferrer"` + `ExternalLink` beside the declared labels.
2. Docs already state new-tab behavior for configured Apifox / online links; UI does not claim new-tab while navigating same-tab.
3. Neighbor markdown path (same help article body): non-anchor external URLs forced to `_blank`; covered by existing vitest assert on rendered HTML.
4. Related reading / pagination inside help are **buttons** that call `openDocument` (in-shell navigation) - they do **not** claim new-tab/window, so not a leak under this ticket.

## Neighbor inventory (not modified)
| Surface | Hint form | Activation | Note |
| --- | --- | --- | --- |
| `knowledge-library.tsx` sources / editor links | label + `ExternalLink`; knowledge article says external sources open in a new tab | `target="_blank" rel="noopener noreferrer"` via `safeKnowledgeSourceUrl` | already faithful; left alone |
| `markdown-content.tsx` external links | implicit contract + tests | `target="_blank"` | already faithful |
| `council-observation.tsx` `SourceLink` / `council.tsx` view-source | title or view-source + often ExternalLink | `target="_blank" rel="noopener noreferrer"` | reading source; left alone |
| `skill-detail.tsx` guide source | label + ArrowUpRight | `target="_blank" rel="noreferrer"` | still new browsing context; left alone |
| personal-agent ExternalLink button (view in original project) | icon only | **no href / no ordinary reading URL** | out of deps (not a reading link consumer) |

No suitable consumer showed an explicit new-tab/window hint whose primary activation stayed in the same tab. Hint forms already include `target=_blank` / `rel` / ExternalLink / docs copy - not BLOCKED.

## Scope done
- Inventory + evidence only.
- Handoff file.
- No product / test source edits (would be fake-complete without a leak).

## Not done / PARK
- **A23-N02 residual PARK KEEP:** `formatCreativeAssetDuration` tiny-positive / `formatStorage` small-positive - untouched.
- External load success / network failure when opening new tab - out of ticket scope.
- No invent URLs/targets; no download/provenance/cross-browser restore; no modifier-key contract change.
- A25-N03 help search shortcut binding left alone (no collision).
- payment / G-04 / Decision / GPU / harness / face untouched.
- No push / PR.

## Files
- this handoff only

## Vitest
Neighbor (existing external-link `_blank` coverage; not new):
```
cd web && npx vitest run lib/orafo/markdown.test.ts
```
**25 passed** (includes external link target=_blank / noopener noreferrer assert).

No new A25-N06 test file (CLEAR; no leak to lock beyond inventory).

## AC one-liner
Help/docs reading links that declare new-tab (online docs / Apifox reading + docs; knowledge sources; markdown externals) already open a new browsing context on primary activation via target=_blank; no hint-vs-same-tab leak found -> CLEAR-by-inventory.

## Bans respected
No invent URLs/targets; no download/provenance/cross-browser restore; no modifier-key contract change; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; A25-N03 not reworked; no push/PR; local commit only.
