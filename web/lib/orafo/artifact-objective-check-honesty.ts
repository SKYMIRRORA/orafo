/**
 * A21-N02 — 单类产物客观检查与补证矩阵（thin honesty）。
 *
 * For ONE artifact type at a time:
 * - evaluate required evidence slots against a fixed matrix
 * - outcomes: pass | fail | not_assessable | needs_evidence
 * - not_assessable ≠ fail ≠ pass ≠ needs_evidence
 * - missing / incomplete / not_assessable NEVER auto-pass 验收
 *
 * Human review / adoption stays a separate UI gate; this lib is objective evidence only.
 * Do not invent openInAgent / payment / G-04 / Decision / GPU / harness fake.
 */
export const ARTIFACT_OBJECTIVE_CHECK_ATTR = 'data-artifact-objective-check' as const;

/** Distinct honesty outcomes — never collapse not_assessable into fail or pass. */
export type ArtifactObjectiveOutcome = 'pass' | 'fail' | 'not_assessable' | 'needs_evidence';

/** Supported single artifact types for this tip (one type per assessment call). */
export type ArtifactTypeKey = 'local.asset_inspect' | 'local.text_prepare';

export type EvidenceSlotStatus = 'satisfied' | 'violated' | 'missing' | 'not_assessable';

export type EvidenceSlotResult = {
  id: string;
  required: boolean;
  status: EvidenceSlotStatus;
  note?: string;
};

export type ArtifactObjectiveAssessment = {
  artifactType: ArtifactTypeKey;
  outcome: ArtifactObjectiveOutcome;
  /** true ONLY when outcome === 'pass'. Incomplete / not_assessable never auto-pass. */
  allowAcceptance: boolean;
  slots: EvidenceSlotResult[];
  missing: string[];
  notAssessable: string[];
  failed: string[];
  message: string;
  dataAttr: typeof ARTIFACT_OBJECTIVE_CHECK_ATTR;
  dataState: ArtifactObjectiveOutcome;
};

export type ArtifactEvidenceInput = {
  /** Machine contract flag from the artifact receipt. null/undefined → not_assessable. */
  contractPassed: boolean | null | undefined;
  /** Deterministic check codes from the artifact. null/undefined → not_assessable. */
  checks: readonly string[] | null | undefined;
  /** Payload present for this type (image blob / text body). null/undefined → not_assessable. */
  payloadPresent: boolean | null | undefined;
  /** Refs list; when required by matrix, absent/empty → needs_evidence / not_assessable. */
  refs?: readonly string[] | null | undefined;
};

type MatrixRow = { id: string; required: boolean; field: keyof ArtifactEvidenceInput };

const MATRIX: Record<ArtifactTypeKey, readonly MatrixRow[]> = {
  'local.asset_inspect': [
    { id: 'contract', required: true, field: 'contractPassed' },
    { id: 'checks', required: true, field: 'checks' },
    { id: 'payload', required: true, field: 'payloadPresent' },
    { id: 'refs', required: true, field: 'refs' },
  ],
  'local.text_prepare': [
    { id: 'contract', required: true, field: 'contractPassed' },
    { id: 'checks', required: true, field: 'checks' },
    { id: 'payload', required: true, field: 'payloadPresent' },
  ],
};

function slotContract(value: boolean | null | undefined): EvidenceSlotStatus {
  if (value === null || value === undefined) return 'not_assessable';
  return value ? 'satisfied' : 'violated';
}

function slotChecks(value: readonly string[] | null | undefined): EvidenceSlotStatus {
  if (value === null || value === undefined) return 'not_assessable';
  if (value.length === 0) return 'missing';
  return 'satisfied';
}

function slotPresent(value: boolean | null | undefined): EvidenceSlotStatus {
  if (value === null || value === undefined) return 'not_assessable';
  return value ? 'satisfied' : 'missing';
}

function slotRefs(value: readonly string[] | null | undefined): EvidenceSlotStatus {
  if (value === null || value === undefined) return 'not_assessable';
  if (value.length === 0) return 'missing';
  return 'satisfied';
}

function evaluateSlot(
  field: keyof ArtifactEvidenceInput,
  input: ArtifactEvidenceInput,
): EvidenceSlotStatus {
  switch (field) {
    case 'contractPassed':
      return slotContract(input.contractPassed);
    case 'checks':
      return slotChecks(input.checks);
    case 'payloadPresent':
      return slotPresent(input.payloadPresent);
    case 'refs':
      return slotRefs(input.refs);
    default:
      return 'not_assessable';
  }
}

function outcomeMessage(
  artifactType: ArtifactTypeKey,
  outcome: ArtifactObjectiveOutcome,
  missing: string[],
  notAssessable: string[],
  failed: string[],
): string {
  if (outcome === 'pass') return '';
  if (outcome === 'fail') {
    return `产物客观检查未通过（${artifactType}；失败项：${failed.join('、')}）；不会自动验收。`;
  }
  if (outcome === 'needs_evidence') {
    return `产物客观检查缺证待补（${artifactType}；缺：${missing.join('、')}）；不会因缺证自动验收。`;
  }
  return `产物客观检查暂不可判断（${artifactType}；不可判断：${notAssessable.join('、')}）；not_assessable ≠ 通过，不会自动验收。`;
}

/**
 * Single-artifact-type objective check + evidence/supplement matrix.
 * Priority: fail > not_assessable > needs_evidence > pass.
 * allowAcceptance is true only for pass.
 */
export function assessArtifactObjective(
  artifactType: ArtifactTypeKey,
  evidence: ArtifactEvidenceInput,
): ArtifactObjectiveAssessment {
  const matrix = MATRIX[artifactType];
  const slots: EvidenceSlotResult[] = matrix.map((row) => ({
    id: row.id,
    required: row.required,
    status: evaluateSlot(row.field, evidence),
  }));

  const required = slots.filter((s) => s.required);
  const failed = required.filter((s) => s.status === 'violated').map((s) => s.id);
  const notAssessable = required.filter((s) => s.status === 'not_assessable').map((s) => s.id);
  const missing = required.filter((s) => s.status === 'missing').map((s) => s.id);

  let outcome: ArtifactObjectiveOutcome;
  if (failed.length > 0) outcome = 'fail';
  else if (notAssessable.length > 0) outcome = 'not_assessable';
  else if (missing.length > 0) outcome = 'needs_evidence';
  else outcome = 'pass';

  return {
    artifactType,
    outcome,
    allowAcceptance: outcome === 'pass',
    slots,
    missing,
    notAssessable,
    failed,
    message: outcomeMessage(artifactType, outcome, missing, notAssessable, failed),
    dataAttr: ARTIFACT_OBJECTIVE_CHECK_ATTR,
    dataState: outcome,
  };
}

/** Map local-production recipe → single artifact type key (one type per call). */
export function localRecipeArtifactType(
  recipe: 'text.prepare' | 'asset.inspect' | string,
): ArtifactTypeKey | null {
  if (recipe === 'asset.inspect') return 'local.asset_inspect';
  if (recipe === 'text.prepare') return 'local.text_prepare';
  return null;
}

/**
 * Thin helper for existing local-production acceptance UI/API.
 * Unknown recipe → not_assessable (never invent a pass).
 */
export function assessLocalProductionAcceptance(input: {
  recipe: string;
  contractPassed?: boolean | null;
  checks?: readonly string[] | null;
  refs?: readonly string[] | null;
  payloadPresent?: boolean | null;
}): ArtifactObjectiveAssessment {
  const artifactType = localRecipeArtifactType(input.recipe);
  if (!artifactType) {
    return {
      artifactType: 'local.asset_inspect',
      outcome: 'not_assessable',
      allowAcceptance: false,
      slots: [],
      missing: [],
      notAssessable: ['artifact_type'],
      failed: [],
      message:
        '产物类型未知，客观检查暂不可判断；not_assessable ≠ 通过，不会自动验收。',
      dataAttr: ARTIFACT_OBJECTIVE_CHECK_ATTR,
      dataState: 'not_assessable',
    };
  }
  return assessArtifactObjective(artifactType, {
    contractPassed: input.contractPassed,
    checks: input.checks,
    refs: input.refs,
    payloadPresent: input.payloadPresent,
  });
}

/** UI data-attr helper — outcomes stay distinct. */
export function artifactObjectiveCheckDataProps(
  outcome: ArtifactObjectiveOutcome,
): { [ARTIFACT_OBJECTIVE_CHECK_ATTR]: ArtifactObjectiveOutcome } {
  return { [ARTIFACT_OBJECTIVE_CHECK_ATTR]: outcome };
}