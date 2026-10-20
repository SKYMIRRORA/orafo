# Film transcription start addendum v3

Root authorized this narrow completion on 2026-10-04. It does not modify the previous sealed contract documents.

The seventeenth closed operation is `transcript-start`. Its target is an existing film-owned audio entity. Input is `{takeId, sourceRange: {startTick, endTick, timebase: 1000}, language, granularity}` where granularity is `sentence` or `word`. The Take must belong to that target and, when an original usage is selected, match that usage's fixed Take. Existing source-duration, language, size and unresolved-outcome rules remain enforced by `transcript.start`.

The adapter maps to that one existing command primitive. Preview executes only inside a rollback-only savepoint and creates no durable transcription job, outbox or dispatch. Apply stores exactly one transcription job under the film command ID in the original transaction. The existing transcription worker consumes it after commit. Neither a new scheduler nor a new provider adapter is added. The full-semantic film command receipt recovers a lost response without a second POST; repeated identical command IDs replay the original single job.

No subtitles are guessed from prose or duration. The provider transcript must exist before typed correction, caption mapping and explicit adoption. Pending or unresolved transcription jobs are visible in film readiness. Provider capability, real ASR accuracy and final human timing review remain separate from transaction acceptance.
