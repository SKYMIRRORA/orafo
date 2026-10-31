import { describe, expect, it } from 'vitest';
import type { BotTask } from './bot-agent-crosslink';
import {
  checkProductionReceiptEvidenceSourceConsistency,
  gateAcceptanceWithEvidenceConsistency,
  productionReceiptEvidenceSourceDataProps,
  productionReceiptFromLocalArtifact,
  reviewEvidenceFromBotTask,
  type ProductionOriginalReceipt,
  type P1FReviewEvidenceSource,
} from './production-receipt-evidence-source-honesty';

const RUN = 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee';
const TASK = '11111111-2222-3333-4444-555555555555';
const ARTIFACT = '99999999-8888-7777-6666-555555555555';

function receipt(overrides: Partial<ProductionOriginalReceipt> = {}): ProductionOriginalReceipt {
  return {
    runId: RUN,
    taskId: TASK,
    artifactIds: [ARTIFACT],
    refs: [`asset:${ARTIFACT}`],
    ...overrides,
  };
}

function evidence(overrides: Partial<P1FReviewEvidenceSource> = {}): P1FReviewEvidenceSource {
  return {
    taskId: TASK,
    status: 'review',
    resultRef: RUN,
    ...overrides,
  };
}

describe('checkProductionReceiptEvidenceSourceConsistency', () => {
  it('both omitted → not_assessable, applicable false (objective-only path unblocked)', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(undefined, undefined);
    expect(c.outcome).toBe('not_assessable');
    expect(c.applicable).toBe(false);
    expect(c.allowAcceptance).toBe(false);
  });

  it('evidence without receipt → missing_receipt; do not invent from resultRef', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(null, evidence());
    expect(c.outcome).toBe('missing_receipt');
    expect(c.allowAcceptance).toBe(false);
    expect(c.mismatches).toContain('receipt');
  });

  it('receipt without evidence → missing_evidence; do not pretend production complete', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(receipt(), null);
    expect(c.outcome).toBe('missing_evidence');
    expect(c.allowAcceptance).toBe(false);
    expect(c.mismatches).toContain('evidence');
  });

  it('matching runId as resultRef + review status → consistent; allowAcceptance true', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(receipt(), evidence());
    expect(c.outcome).toBe('consistent');
    expect(c.allowAcceptance).toBe(true);
    expect(c.mismatches).toEqual([]);
  });

  it('resultRef matching artifact ref → consistent', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt(),
      evidence({ resultRef: `asset:${ARTIFACT}` }),
    );
    expect(c.outcome).toBe('consistent');
    expect(c.allowAcceptance).toBe(true);
  });

  it('resultRef matching artifact:id prefix → consistent', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt(),
      evidence({ resultRef: `artifact:${ARTIFACT}` }),
    );
    expect(c.outcome).toBe('consistent');
    expect(c.allowAcceptance).toBe(true);
  });

  it('resultRef mismatch → inconsistent; never silent accept', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt(),
      evidence({ resultRef: 'local:mock-invented' }),
    );
    expect(c.outcome).toBe('inconsistent');
    expect(c.allowAcceptance).toBe(false);
    expect(c.mismatches).toContain('resultRef');
  });

  it('taskId mismatch → inconsistent', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt({ taskId: TASK }),
      evidence({ taskId: '00000000-0000-0000-0000-000000000099', resultRef: RUN }),
    );
    expect(c.outcome).toBe('inconsistent');
    expect(c.mismatches).toContain('taskId');
    expect(c.allowAcceptance).toBe(false);
  });

  it('status not review → inconsistent', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt(),
      evidence({ status: 'done' }),
    );
    expect(c.outcome).toBe('inconsistent');
    expect(c.mismatches).toContain('status');
    expect(c.allowAcceptance).toBe(false);
  });

  it('blank runId → not_assessable', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt({ runId: '   ' }),
      evidence({ resultRef: undefined }),
    );
    expect(c.outcome).toBe('not_assessable');
    expect(c.allowAcceptance).toBe(false);
  });

  it('no resultRef but shared taskId → consistent (resultRef optional)', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt({ taskId: TASK }),
      evidence({ resultRef: undefined }),
    );
    expect(c.outcome).toBe('consistent');
    expect(c.allowAcceptance).toBe(true);
  });

  it('no resultRef and no receipt.taskId → not_assessable (do not invent link)', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt({ taskId: undefined }),
      evidence({ resultRef: undefined }),
    );
    expect(c.outcome).toBe('not_assessable');
    expect(c.mismatches).toContain('shared_identity');
    expect(c.allowAcceptance).toBe(false);
  });

  it('openInAgent present is ignored as production proof', () => {
    const c = checkProductionReceiptEvidenceSourceConsistency(
      receipt(),
      evidence({ openInAgent: '#projects?taskId=x', resultRef: RUN }),
    );
    expect(c.outcome).toBe('consistent');
    expect(c.allowAcceptance).toBe(true);
  });
});

describe('helpers', () => {
  it('productionReceiptFromLocalArtifact refuses blank runId', () => {
    expect(productionReceiptFromLocalArtifact({ runId: '  ' })).toBeNull();
  });

  it('productionReceiptFromLocalArtifact keeps refs without inventing', () => {
    const r = productionReceiptFromLocalArtifact({
      runId: RUN,
      taskId: TASK,
      artifactId: ARTIFACT,
      refs: [`asset:${ARTIFACT}`, '  '],
    });
    expect(r).toEqual({
      runId: RUN,
      taskId: TASK,
      planId: undefined,
      artifactIds: [ARTIFACT],
      refs: [`asset:${ARTIFACT}`],
    });
  });

  it('reviewEvidenceFromBotTask only when status=review; does not invent resultRef', () => {
    const review: Pick<BotTask, 'id' | 'status' | 'resultRef' | 'openInAgent'> = {
      id: TASK,
      status: 'review',
    };
    expect(reviewEvidenceFromBotTask(review)).toEqual({ taskId: TASK, status: 'review' });
    expect(reviewEvidenceFromBotTask({ ...review, status: 'running' })).toBeNull();
    expect(
      reviewEvidenceFromBotTask({ ...review, resultRef: `run:${RUN}`, openInAgent: '#projects' }),
    ).toEqual({
      taskId: TASK,
      status: 'review',
      resultRef: `run:${RUN}`,
      openInAgent: '#projects',
    });
  });
});

describe('gateAcceptanceWithEvidenceConsistency (compose A21-N02)', () => {
  it('both omitted → objective gate alone', () => {
    const g = gateAcceptanceWithEvidenceConsistency({
      objectiveAllowAcceptance: true,
    });
    expect(g.consistency.applicable).toBe(false);
    expect(g.allowAcceptance).toBe(true);

    const blocked = gateAcceptanceWithEvidenceConsistency({
      objectiveAllowAcceptance: false,
    });
    expect(blocked.allowAcceptance).toBe(false);
  });

  it('objective pass + consistent → allow', () => {
    const g = gateAcceptanceWithEvidenceConsistency({
      objectiveAllowAcceptance: true,
      receipt: receipt(),
      evidence: evidence(),
    });
    expect(g.allowAcceptance).toBe(true);
    expect(g.consistency.outcome).toBe('consistent');
  });

  it('objective pass + inconsistent → block', () => {
    const g = gateAcceptanceWithEvidenceConsistency({
      objectiveAllowAcceptance: true,
      receipt: receipt(),
      evidence: evidence({ resultRef: 'wrong' }),
    });
    expect(g.allowAcceptance).toBe(false);
    expect(g.consistency.outcome).toBe('inconsistent');
  });

  it('objective fail + consistent → still block', () => {
    const g = gateAcceptanceWithEvidenceConsistency({
      objectiveAllowAcceptance: false,
      receipt: receipt(),
      evidence: evidence(),
    });
    expect(g.allowAcceptance).toBe(false);
  });

  it('data-attr helper keeps outcome distinct', () => {
    expect(productionReceiptEvidenceSourceDataProps('missing_receipt')).toEqual({
      'data-production-receipt-evidence-source': 'missing_receipt',
    });
  });
});
