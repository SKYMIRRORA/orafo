# Film speech reading confirmation addendum v2

This is a narrow addition authorized by Root on 2026-10-04. The previous contract and addendum remain unchanged.

The closed `film.step.apply` operation union adds `speech-reading-confirm` with `target: {entityId, revision}` and input `{dictionaryId, documentId, segmentId, previewDigest}`. It maps to the existing `pronunciation.confirm` primitive with exactly one selected sentence. The dictionary must already exist, the document must belong to the chosen film audio object, and the digest must match the actual sent-text preview. It does not create pronunciation rules, rewrite the sentence, select audio or call a provider. If no pronunciation rule matches, the existing speech contract permits an absent reading with `readingId: ""`; a fake dictionary is never created to pass this check.

Reading identity is derived from command ID, operation kind and sentence ID. Preview and apply use the original command transaction. The plan explicitly lists volatile audit fields `created_at`, `updated_at`, and `document.segments[].reading.confirmedAt`. Only those fields are removed when comparing plan changes to actual changes; actual command result and receipt retain the real timestamps. Before/after rows are merged by resource into first-before and last-after, with unique field names, so the full change group has no duplicate resource entries.

`FrozenFilmUsageV1` records the actual timeline/source timebases and playback rate, plus an exact rational source end. The legacy integer `sourceEndTick` is only emitted when exact; a fractional source end is explicitly unsupported by this bounded mutation entrance. No source duration is inferred from a suggested shot duration.

`film-context.renderHint` uses the lowest actually supported render contract: V2 for ordinary media including playback-rate changes, V3 only with explicit clip visual controls, V4 with audio fades, V5 with picture motion. It does not invent controls to promote a version.

Verification remains bounded: isolated PostgreSQL fixtures and HTTP requests prove transaction, identity, collision and recovery behavior. They do not prove real-provider media quality or whole-film human acceptance.

## Explicit material in coverage confirmation

The `coverage-confirm` film input requires `{linkId, takeId, reason}`. This is the exact Take the author is confirming. The existing `coverage.confirm` primitive accepts this field only while running the bounded film compiler. It fixes the selected link to that Take (advancing that link revision when needed) and appends the explicit human confirmation in the same command transaction. The compiler exposes both changes in the original complete script row. Confirmation identity is derived from the film command and link ID. General `coverage.confirm` remains compatible with its existing input and semantics.

Context human confirmation is evaluated per actual link/shot. Another shot sharing the same requirement does not inherit a confirmation. A voice use is considered complete only when its exact source range covers the real audio asset; a 50 ms excerpt cannot satisfy a whole-sentence readiness claim. Cancelled Runs with unresolved provider attempts remain unknown. Delivery listing uses the real frozen `snapshot.project.branchId`.
