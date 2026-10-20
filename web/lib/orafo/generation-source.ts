export type TargetSnapshot = { schemaVersion: 1; entityId: string; revision: number };
export type ExecutionSummary = { schemaVersion: 1; operationId: string; modality: "text" | "image"; providerModel: string; providerAdapter: string; dispatchState: "attempted" };
export type FailureSource = { targetSnapshot?: TargetSnapshot; execution?: ExecutionSummary; providerRequestId?: string };

function own(source: unknown, key: string): unknown {
  return source && typeof source === "object" && !Array.isArray(source) && Object.prototype.hasOwnProperty.call(source, key)
    ? (source as Record<string, unknown>)[key] : undefined;
}

export function recordedString(source: unknown, key: string): string | undefined {
  const value = own(source, key);
  return typeof value === "string" && value.trim() && !/[\u0000-\u001f\u007f]/.test(value) ? value : undefined;
}

export function readTargetSnapshot(value: unknown, entityId?: string): TargetSnapshot | undefined {
  const targetId = recordedString(value, "entityId");
  const revision = own(value, "revision");
  if (own(value, "schemaVersion") !== 1 || !targetId || entityId !== undefined && targetId !== entityId || typeof revision !== "number" || !Number.isSafeInteger(revision) || revision <= 0) return undefined;
  return { schemaVersion: 1, entityId: targetId, revision };
}

export function recordedTargetSnapshot(source: unknown, entityId?: string): TargetSnapshot | undefined {
  return readTargetSnapshot(own(source, "targetSnapshot"), entityId);
}

export function targetHasUpdated(value: unknown, entityId: string, currentRevision?: number): boolean {
  const target = readTargetSnapshot(value, entityId);
  return !!target && typeof currentRevision === "number" && Number.isSafeInteger(currentRevision) && currentRevision > target.revision;
}

export function readExecutionSummary(value: unknown, modality: string): ExecutionSummary | undefined {
  const operationId = recordedString(value, "operationId");
  const providerModel = recordedString(value, "providerModel");
  const providerAdapter = recordedString(value, "providerAdapter");
  const recordedModality = own(value, "modality");
  if (own(value, "schemaVersion") !== 1 || own(value, "dispatchState") !== "attempted" || (recordedModality !== "image" && recordedModality !== "text") || recordedModality !== modality || !operationId || !providerModel || !providerAdapter) return undefined;
  return { schemaVersion: 1, operationId, modality: recordedModality, providerModel, providerAdapter, dispatchState: "attempted" };
}

export function failureSource(run: { modality: string; scope: { objectIds?: string[] }; targetSnapshot?: unknown; result?: unknown }): FailureSource | undefined {
  const targetSnapshot = run.scope.objectIds?.length === 1 ? readTargetSnapshot(run.targetSnapshot, run.scope.objectIds[0]) : undefined;
  const execution = readExecutionSummary(own(run.result, "execution"), run.modality);
  const providerRequestId = recordedString(run.result, "providerRequestId");
  if (!targetSnapshot && !execution && !providerRequestId) return undefined;
  return { ...(targetSnapshot ? { targetSnapshot } : {}), ...(execution ? { execution } : {}), ...(providerRequestId ? { providerRequestId } : {}) };
}
