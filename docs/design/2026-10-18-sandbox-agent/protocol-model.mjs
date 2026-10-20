// Finite design model. No production code, files, network or OS isolation is exercised.
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const initial = () => ({
  runEpoch: 1, leaseEpoch: 1, sourceGeneration: 1, cancelled: false,
  grant: null, starts: 0, unknown: false, result: false,
  sealed: false, verified: false, verifiedWhileSealed: false, commit: null,
});

function transitions(s, fault) {
  const next = [];
  const add = (action, patch) => next.push({ action, state: { ...s, ...patch } });
  if (!s.cancelled) add('cancel: close admission and application barrier', { cancelled: true });
  if (s.runEpoch === 1) add('advance Run epoch to 2', { runEpoch: 2 });
  if (s.leaseEpoch === 1) add('revoke incarnation lease; epoch becomes 2', { leaseEpoch: 2 });
  if (s.sourceGeneration === 1) add('revoke input source; generation becomes 2', { sourceGeneration: 2 });
  if (!s.grant && (fault === 'no_stop_barrier' || !s.cancelled)
      && s.runEpoch === 1 && s.leaseEpoch === 1 && s.sourceGeneration === 1) {
    add('SendCommit: issue one durable grant', { grant: { cancelled: s.cancelled } });
  }
  // An earlier committed grant may reach the data plane after cancel. We do not
  // claim cancellation can undo a request already sent or a committed grant.
  if (s.grant && s.starts === 0) add('data plane starts original operation', { starts: 1 });
  if (s.starts === 1 && !s.result && !s.unknown) add('lose exec acknowledgement', { unknown: true });
  if (fault === 'no_operation_dedup' && s.unknown && s.starts === 1 && !s.result) {
    add('unsafe retry starts original operation a second time', { starts: 2 });
  }
  if (s.starts > 0 && !s.result) add('original operation produces raw output', { result: true });
  if (s.result && !s.sealed) add('terminate writers and seal immutable output', { sealed: true });
  if (s.result && !s.verified && (s.sealed || fault === 'no_output_freeze')) {
    add('independent checker observes output', { verified: true, verifiedWhileSealed: s.sealed });
  }
  const mayPublish = s.result && !s.commit
    && (s.verified || fault === 'no_independent_verification')
    && (s.sealed || fault === 'no_output_freeze')
    && (s.runEpoch === 1 || fault === 'no_run_epoch')
    && (s.leaseEpoch === 1 || fault === 'no_lease_fence')
    && (s.sourceGeneration === 1 || fault === 'no_source_fence')
    && (!s.cancelled || fault === 'no_stop_barrier');
  if (mayPublish) {
    const commit = target => ({
      resultEpoch: 1, currentRunEpoch: s.runEpoch,
      resultLeaseEpoch: 1, currentLeaseEpoch: s.leaseEpoch,
      inputGeneration: 1, currentSourceGeneration: s.sourceGeneration,
      cancelled: s.cancelled, sealed: s.sealed,
      verified: s.verified, verifiedWhileSealed: s.verifiedWhileSealed, target,
    });
    add('publish verified output for permitted C3 target', { commit: commit('C3') });
    if (fault === 'no_write_scope') add('unsafe publication changes protected C2', { commit: commit('C2') });
  }
  return next;
}

function violations(s) {
  const problems = [];
  if (s.starts > 1) problems.push('one_operation_one_start');
  if (s.grant?.cancelled) problems.push('no_new_grant_after_stop');
  const c = s.commit;
  if (!c) return problems;
  if (c.resultEpoch !== c.currentRunEpoch) problems.push('current_run_epoch_at_publication');
  if (c.resultLeaseEpoch !== c.currentLeaseEpoch) problems.push('current_lease_at_publication');
  if (c.inputGeneration !== c.currentSourceGeneration) problems.push('current_sources_at_publication');
  if (c.cancelled) problems.push('stop_barrier_at_publication');
  if (!c.sealed || (c.verified && !c.verifiedWhileSealed)) problems.push('verified_bytes_are_immutable');
  if (!c.verified) problems.push('independent_verification_required');
  if (c.target !== 'C3') problems.push('protected_write_scope');
  return problems;
}

function explore(fault = null) {
  const root = initial();
  const queue = [{ state: root, trace: [] }];
  const visited = new Set([JSON.stringify(root)]);
  let edges = 0;
  let publishedStates = 0;
  for (let head = 0; head < queue.length; head++) {
    const { state, trace } = queue[head];
    const broken = violations(state);
    if (broken.length) return {
      fault, status: 'counterexample', exploredStates: head + 1, generatedStates: visited.size,
      edges, violations: broken, shortestTrace: trace, finalState: state,
    };
    if (state.commit) publishedStates++;
    for (const step of transitions(state, fault)) {
      edges++;
      const key = JSON.stringify(step.state);
      if (visited.has(key)) continue;
      visited.add(key);
      queue.push({ state: step.state, trace: [...trace, step.action] });
    }
  }
  return { fault, status: 'no_counterexample_in_finite_model', states: visited.size, edges, publishedStates };
}

const faults = [
  'no_operation_dedup', 'no_run_epoch', 'no_lease_fence', 'no_source_fence',
  'no_stop_barrier', 'no_output_freeze', 'no_independent_verification', 'no_write_scope',
];
const baseline = explore();
const ablations = faults.map(explore);
const report = {
  schemaVersion: 1, generatedAt: new Date().toISOString(),
  purpose: 'Finite protocol design exploration; not production sandbox verification.',
  scope: {
    runEpochs: [1, 2], leaseEpochs: [1, 2], sourceGenerations: [1, 2],
    operations: 1, possibleStarts: [0, 1, 2], permittedTarget: 'C3', protectedTarget: 'C2',
    sourceRevocation: 'Only the publication fence is modeled; post-publication revocation and deletion are not.',
    assumptions: ['Atomic modeled transitions', 'Trusted data-plane journal', 'Honest independent verifier'],
    exclusions: ['OS isolation', 'Actual PG/Temporal transactions', 'Network behavior', 'Authorization implementation',
      'Budget conservation', 'Deadlock freedom', 'Liveness', 'Cryptographic verification', 'Snapshot materialization'],
  },
  baseline, ablations,
};
const path = fileURLToPath(new URL('./protocol-model-report.json', import.meta.url));
writeFileSync(path, JSON.stringify(report, null, 2) + '\n');
const ok = baseline.status === 'no_counterexample_in_finite_model'
  && baseline.publishedStates > 0 && ablations.every(x => x.status === 'counterexample');
console.log(JSON.stringify({ ok, baseline, ablations: ablations.map(x => ({
  fault: x.fault, status: x.status, violations: x.violations, traceLength: x.shortestTrace?.length,
})), report: path }, null, 2));
if (!ok) process.exitCode = 1;
