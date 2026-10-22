# File checkpoints for explicit Python execution

Execution workspaces use migration `097_sandbox_workspaces.sql` and the existing
Python Run, source pins, inspection and verified artifact records. They persist
JSON, UTF-8 text and PNG files; they do not preserve live process memory. The
workspace expires after seven days and holds at most ten immutable checkpoints.
Expired payload bytes are removed by `CollectExpiredExecutionCheckpointFiles`;
manifest, original Run/operation identities and command receipts remain.

All routes below are relative to `/api/v1/runtime` and require the original
author's authenticated project/branch access.

1. `POST /sandbox/workspaces` with `{id, projectId, branchId, name}` creates a
   workspace pinned to the configured Python environment. Keep this original ID.
2. `POST /sandbox/workspaces/{id}/leases` with
   `{id: commandID, ownerId: futurePythonRunID, expectedRevision, expectedEpoch}`
   acquires one writer lease for 300 seconds. Use returned revision and epoch.
   An exact command retry returns the first receipt without extending its TTL.
3. Submit the explicit code through `POST /sandbox/python-executions` with the
   original request and an optional `workspace` binding:

   ```json
   {
     "id": "execution-workspace-uuid",
     "checkpointId": "current-checkpoint-uuid-or-empty-string",
     "expectedRevision": 2,
     "leaseEpoch": 1,
     "ownerId": "the-new-python-run-uuid"
   }
   ```

   Optional `checkpointSHA256` and `profileDigest` are exact checks; the server
   always freezes them in the Run binding. The new Run must explicitly include
   every original source asset of its base checkpoint, with unchanged source
   generation, use authorization revision, hash and size. The union remains
   bounded to sixteen assets. Omitted `workspace` preserves the old Python wire.
4. Poll the original Run. Only after it succeeds, explicitly
   `POST /sandbox/workspaces/{id}/checkpoints` with
   `{id: checkpointID, runId, expectedRevision, leaseEpoch}`. Save independently
   verifies sealed, termination-proven original outputs and binds manifest/CAS
   to profile, program, source pins, actual file bytes and the original operation.
   It advances the workspace revision and current base once. A successfully saved
   writer may hand off immediately to a new owner through step 2; running or
   uncommitted writers retain their lease. Every handoff advances the epoch.
5. Read metadata with `GET /sandbox/workspaces/{id}` or
   `GET /sandbox/workspaces/{id}/checkpoints`; read one immutable manifest at
   `/checkpoints/{checkpointID}` and a bounded file at
   `/checkpoints/{checkpointID}/files/{slot}`.
6. `POST /sandbox/workspaces/{id}/restore` with
   `{id: commandID, checkpointId, expectedRevision, leaseEpoch, ownerId}` only
   changes the base and increments revision. It never starts a Run or replays
   external effects. A later new Run must acquire its own lease and explicitly
   submit its code against that restored base.

The trusted guest manifest adds `contextFiles` with exact slot/type/byte/hash/path
metadata. Files are read-only at `/input/workspace/result.json`, `result.txt` and
`result.png`. Python reports `contextInputs`; the control plane independently
checks these against the actual frozen request. User programs cannot replace the
trusted report. No checkpoint slot accepts executable files, arbitrary paths,
credentials or ledger storage.

For a dropped response, GET `/sandbox/workspaces/{id}/commands/{commandID}` to
recover the original receipt `{command:{id,kind,requestHash,response,createdAt}}`.
`response` is the original workspace/checkpoint object. Do not infer success from
a later workspace revision or replace a pending command ID. Missing receipts,
unknown external operations and stale epochs do not authorize new effects.

Source withdrawal, expiry, file/manifest mismatch, cross-scope access and profile
incompatibility block reads/restores/commit. A new writer's epoch does not hide
still-valid successful original Run resources. It does stop a stale writer from
first dispatch and from publishing a result produced after losing its lease.

The task-owned extended test launcher is separate from the prior Python runner:
`orafo-sandbox-extended-20261021`, owner `sandbox-extended-20261021`, port 8814.
Build with `--build-arg LAUNCHER_OWNER=sandbox-extended-20261021`, then use
`prepare_python_container.mjs <container> sandbox-extended-20261021`. The measured
new guest changes its Python profile digest; use its generated profile and mTLS
identity. Do not replace the old runner or reuse its fixed profile digest.
