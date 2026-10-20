# Root review addendum — trusted message reconstruction

This append-only addendum supersedes the unchecked-base assumption in the first implementation handoff. It adds no API, migration, scheduler, tool authority or provider call.

Root found that an uncompressed render with a valid source fence could delete required messages if the internal caller changed both `Request.Messages` and `Render.Messages`. Real PostgreSQL reproduced deletion of the current goal, exact input-receipt frame and prior assistant/tool history. The before log retains these three failures. A preceding failed attempt used the old ephemeral PostgreSQL port after its test container restart; that environment failure is separately retained and is not counted as the reproduction.

The final admission now reads the existing immutable retrieval at the deterministic ID for the original Run/step. Its exact request and full digest must match. It rebuilds the base using the original Run Prompt, frozen Brief, current goal and that record's selected values. `Compile` continues to frame memories as user-level scoped material. No caller-supplied message is an input to this reconstruction, and no fresh memory search is performed.

The same transaction then appends exact original input receipts and actual settled history, either verbatim or through the approved deterministic adapter, and compares the complete expected messages with the actual request. It also derives the required historical retrieval pins from the real settled renders/tool replies and refuses omitted or additional pins. Publication checks the trusted base before it can label a derived snapshot published. Original source, permission, memory, plan/control and operation/budget gates remain in force.

After tests cover deletion of goal/frame/history, changing a memory message to system role, dropping a history pin, and injecting fresh system text into the proposed base. Each fails before admission/publication with zero provider calls. Normal uncompressed and compressed paths, durable no-gain, forget races, scoped resources, actual read-tool dispatch, and real Temporal stop/restart/resume continue to pass. The no-gain fixture now supplies its large mandatory material through the actual original POST Prompt rather than an artificial caller render.

The change remains the bounded G06 slice. It does not claim semantic summarization, full Session branching, complete creative canon/decision management, UI delivery, full G06 completion or whole-product completion.
