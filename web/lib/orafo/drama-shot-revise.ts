import type { DramaPrepared, DramaPlan, DramaShotCandidate } from './drama-production';

export const DRAMA_DIRECTOR_INPUT_READ = 'drama.director.input.read';
export const DRAMA_CANDIDATE_SOURCE_REF = 'candidate-source';

export type DramaShotReviseCandidateSummary = {
  artifactId: string;
  generation: number;
  shotCount: number;
  blockerCount: number;
  openDecisionCount: number;
};

export type DramaShotReviseFrozenCandidate = {
  artifactId: string;
  digest?: string;
  kind?: string;
  resourcePresent: boolean;
};

/** Compact view of an opened prior shot candidate that will freeze as candidate-source. */
export function dramaShotReviseCandidateSummary(candidate: DramaShotCandidate): DramaShotReviseCandidateSummary {
  const blockers = Array.isArray(candidate.blockers) ? candidate.blockers.length : 0;
  const payloadBlockers = Array.isArray(candidate.payload?.shots)
    ? candidate.payload.shots.reduce((count, shot) => {
        const list = shot && typeof shot === 'object' && Array.isArray((shot as { executionBlockers?: unknown }).executionBlockers)
          ? (shot as { executionBlockers: unknown[] }).executionBlockers
          : [];
        return count + list.length;
      }, 0)
    : 0;
  const openDecisions = Array.isArray((candidate.payload as { openDecisions?: unknown }).openDecisions)
    ? (candidate.payload as { openDecisions: unknown[] }).openDecisions.length
    : 0;
  return {
    artifactId: candidate.artifactId,
    generation: candidate.generation,
    shotCount: candidate.shots.length,
    blockerCount: Math.max(blockers, payloadBlockers),
    openDecisionCount: openDecisions,
  };
}

/** True when the opened shot candidate is still the current artifact on the plan. */
export function dramaShotReviseCandidateSourceReady(plan: DramaPlan | null | undefined, shotRead: DramaShotCandidate | null | undefined): boolean {
  if (!plan || !shotRead) return false;
  return !!plan.artifacts?.some(artifact => artifact.id === shotRead.artifactId && artifact.taskId === shotRead.taskId && artifact.generation === shotRead.generation && artifact.runId === shotRead.runId);
}

/** Frozen candidate-source identity from a shot.revise prepare receipt. */
export function dramaShotReviseFrozenCandidate(prepared: DramaPrepared): DramaShotReviseFrozenCandidate | null {
  if (prepared.request.taskType !== 'shot.revise') return null;
  const artifactId = prepared.request.candidateArtifactId;
  if (!artifactId) return null;
  const resource = prepared.resources?.find(value => value.inputRefId === DRAMA_CANDIDATE_SOURCE_REF);
  return {
    artifactId,
    digest: typeof resource?.digest === 'string' ? resource.digest : undefined,
    kind: typeof resource?.kind === 'string' ? resource.kind : undefined,
    resourcePresent: !!resource,
  };
}

/** Prepare binding must match the opened shot candidate the author is revising. */
export function dramaShotReviseBindingMatches(prepared: DramaPrepared, shotRead: DramaShotCandidate | null | undefined): boolean {
  const frozen = dramaShotReviseFrozenCandidate(prepared);
  return !!frozen && !!shotRead && frozen.artifactId === shotRead.artifactId && frozen.resourcePresent;
}

export function dramaShotReviseRequiresDirectorInputRead(prepared: DramaPrepared): boolean {
  return dramaShotReviseFrozenCandidate(prepared) !== null;
}

export function dramaShotRevisePrepareNote(hasOpenedCandidate: boolean): string {
  if (!hasOpenedCandidate) {
    return '请先查看当前导演分镜候选，再准备修订；没有打开先验分镜不能准备。绑定后执行中须实际调用 drama.director.input.read 读取 candidate-source。';
  }
  return '修订对象为已打开的固定分镜候选；准备时绑定为先验 candidate-source。绑定不等于实际读取——执行中须通过 drama.director.input.read 真实读取冻结候选；不执行媒体、不扩交接或 DAG。';
}

export function dramaShotReviseInputReadGuidance(): string {
  return `准备绑定不等于实际读取。执行中须通过 ${DRAMA_DIRECTOR_INPUT_READ} 真实读取冻结的 ${DRAMA_CANDIDATE_SOURCE_REF}；选入、交接或仅打开摘要都不是证据。不扩媒体、DAG 或交接。`;
}

/** Soft check on a completed RoleResult-style report: cites candidate-source with at least one read receipt. */
export function dramaShotReviseReportCitesCandidateRead(report: Record<string, unknown> | null | undefined): boolean {
  if (!report || typeof report !== 'object') return false;
  const payload = report.payload;
  if (!payload || typeof payload !== 'object') return false;
  const evidence = (payload as { evidence?: unknown }).evidence;
  if (!evidence || typeof evidence !== 'object') return false;
  const sources = (evidence as { sourceRefIds?: unknown }).sourceRefIds;
  const receipts = (evidence as { readReceiptIds?: unknown }).readReceiptIds;
  if (!Array.isArray(sources) || !Array.isArray(receipts)) return false;
  return sources.includes(DRAMA_CANDIDATE_SOURCE_REF) && receipts.some(value => typeof value === 'string' && value.length > 0);
}


/** Prefer RoleResult-shaped report; fall back to shot_plan payload.evidence. */
export function dramaShotReviseResultCitesCandidateRead(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): boolean {
  if (dramaShotReviseReportCitesCandidateRead(report)) return true;
  if (payload && typeof payload === "object") {
    return dramaShotReviseReportCitesCandidateRead({ payload: payload as Record<string, unknown> });
  }
  return false;
}

export type DramaShotReviseEvidenceLists = {
  sourceRefIds: string[];
  readReceiptIds: string[];
};

function stringIds(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((entry): entry is string => typeof entry === "string" && entry.length > 0) : [];
}

function evidenceFrom(report: Record<string, unknown> | null | undefined): DramaShotReviseEvidenceLists {
  if (!report || typeof report !== "object") return { sourceRefIds: [], readReceiptIds: [] };
  const payload = report.payload;
  const root = payload && typeof payload === "object" ? (payload as { evidence?: unknown }).evidence : (report as { evidence?: unknown }).evidence;
  if (!root || typeof root !== "object") return { sourceRefIds: [], readReceiptIds: [] };
  return {
    sourceRefIds: stringIds((root as { sourceRefIds?: unknown }).sourceRefIds),
    readReceiptIds: stringIds((root as { readReceiptIds?: unknown }).readReceiptIds),
  };
}

/** Soft lists for panel display; empty when the result omitted evidence. */
export function dramaShotReviseResultEvidenceLists(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): DramaShotReviseEvidenceLists {
  const fromReport = evidenceFrom(report);
  if (fromReport.sourceRefIds.length || fromReport.readReceiptIds.length) return fromReport;
  if (payload && typeof payload === "object") return evidenceFrom({ payload: payload as Record<string, unknown> });
  return fromReport;
}

/** Soft panel note: binding ≠ read; server tool receipts remain authoritative. */
export function dramaShotReviseResultEvidenceNote(cites: boolean): string {
  if (cites) {
    return `面板软校验：结果已引用 ${DRAMA_CANDIDATE_SOURCE_REF} 与读取回执。正式门禁仍以服务端 ${DRAMA_DIRECTOR_INPUT_READ} 收据为准；不扩媒体或 DAG。`;
  }
  return `面板软校验：结果未同时引用 ${DRAMA_CANDIDATE_SOURCE_REF} 与 readReceiptIds。准备绑定不是已读；正式门禁仍以服务端实际 ${DRAMA_DIRECTOR_INPUT_READ} 为准。不扩媒体或 DAG。`;
}

/** Adopt-time UX reminder when soft-check failed; never blocks the server gate. */
export function dramaShotReviseAdoptEvidenceWarning(cites: boolean): string | null {
  if (cites) return null;
  return `采用前提示：面板软校验未同时引用 ${DRAMA_CANDIDATE_SOURCE_REF} 与 readReceiptIds。这不是服务端门禁，仍可继续采用；正式结果以实际 ${DRAMA_DIRECTOR_INPUT_READ} 为准。不扩媒体或 DAG。`;
}

