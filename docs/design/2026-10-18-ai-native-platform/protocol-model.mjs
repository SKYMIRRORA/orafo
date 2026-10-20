// Design model only. No imports, network, database, timers, or production code.
// Exhaustively explores a bounded abstraction, not the implementation.

function explore(initial, transitions, invariant, limit = 200000) {
  const queue = [{ state: initial, trace: [] }];
  const visited = new Set([JSON.stringify(initial)]);
  let edges = 0;
  for (let cursor = 0; cursor < queue.length; cursor++) {
    const item = queue[cursor];
    const failure = invariant(item.state);
    if (failure) return { safe: false, states: visited.size, edges, failure, trace: item.trace };
    for (const [action, state] of transitions(item.state)) {
      edges++;
      const key = JSON.stringify(state);
      if (visited.has(key)) continue;
      visited.add(key);
      if (visited.size > limit) throw new Error('Exploration bound exceeded; result is inconclusive');
      queue.push({ state, trace: [...item.trace, action] });
    }
  }
  return { safe: true, states: visited.size, edges };
}

const initialExecution = {
  epoch: 1, controlSeq: 0, open: true, workflowClosed: false,
  phase: 'none', preparedEpoch: 0, grants: 0, grantEpoch: 0,
  sent: false, sendCount: 0, result: false, candidateCount: 0,
  targetRevision: 1, userEdited: false, approved: false,
  applicationEpoch: 0, domainResult: null, collected: false,
  commitAfterCancel: false, invalidApplication: false,
  oldEpochReceipt: false, physicalSendAfterCancel: false,
};

function executionTransitions(mutation = '') {
  return function* (state) {
    const next = (patch) => ({ ...state, ...patch });
    if (state.phase === 'none' && state.open) {
      yield ['prepare', next({ phase: 'prepared', preparedEpoch: state.epoch })];
    }
    const validSend = state.open && state.preparedEpoch === state.epoch && state.targetRevision === 1;
    if (state.phase === 'prepared' && (validSend || mutation === 'omit_send_fence')) {
      yield ['send_commit', next({ phase: 'send_committed', grants: state.grants + 1,
        grantEpoch: state.epoch, commitAfterCancel: !state.open })];
    }
    // A grant committed before cancellation is an in-flight external effect.
    if (state.phase === 'send_committed' && !state.sent) {
      yield ['physical_send', next({ sent: true, sendCount: state.sendCount + 1,
        physicalSendAfterCancel: !state.open })];
    }
    if (state.sent && !state.result && state.phase !== 'unknown') {
      yield ['response_lost', next({ phase: 'unknown' })];
    }
    if (state.sent && !state.result) {
      yield ['observe_original_receipt', next({ phase: 'acknowledged', result: true,
        oldEpochReceipt: state.grantEpoch !== state.epoch })];
    }
    if (state.phase === 'unknown' && mutation === 'resend_unknown') {
      yield ['unsafe_retry_original_effect', next({ sendCount: state.sendCount + 1 })];
    }
    if (state.result && (state.candidateCount === 0 ||
        (mutation === 'omit_candidate_unique' && state.candidateCount === 1))) {
      yield ['register_candidate', next({ candidateCount: state.candidateCount + 1 })];
    }
    if (state.candidateCount === 1 && !state.approved && state.open && state.targetRevision === 1) {
      yield ['user_approves_exact_candidate', next({ approved: true })];
    }
    if (state.approved && !state.applicationEpoch && state.open && state.targetRevision === 1) {
      yield ['prepare_application_intent', next({ applicationEpoch: state.epoch })];
    }
    const validApply = state.open && state.applicationEpoch === state.epoch &&
      state.targetRevision === 1 && state.approved;
    if (state.applicationEpoch && state.domainResult === null &&
        (validApply || mutation === 'omit_application_recheck')) {
      yield ['domain_transaction_apply', next({ domainResult: 'applied', targetRevision: 2,
        invalidApplication: !validApply })];
    }
    if (state.applicationEpoch && state.domainResult === null && !validApply) {
      yield ['domain_transaction_rejects_stale_intent', next({ domainResult: 'rejected' })];
    }
    if (state.domainResult !== null && !state.collected) {
      yield ['collect_original_command_result', next({ collected: true })];
    }
    if (!state.userEdited) {
      yield ['user_edits_document', next({ targetRevision: state.targetRevision + 1, userEdited: true })];
    }
    if (state.open) {
      yield ['cancel_barrier_commit', next({ open: false, controlSeq: state.controlSeq + 1 })];
    }
    if (!state.workflowClosed && state.epoch === 1) {
      yield ['observe_workflow_closed', next({ workflowClosed: true })];
    }
    if (state.workflowClosed && state.epoch === 1) {
      yield ['recover_with_new_epoch', next({ epoch: 2, workflowClosed: false })];
    }
  };
}

function executionInvariant(state) {
  if (state.grants > 1) return 'multiple send grants for one operation';
  if (state.commitAfterCancel) return 'new send commitment after cancellation';
  if (state.sendCount > 1) return 'unknown outcome caused repeated external submission';
  if (state.candidateCount > 1) return 'same result registered twice';
  if (state.invalidApplication) return 'application ignored cancellation, epoch, or source revision';
  if (state.collected && state.domainResult === null) return 'receipt invented a domain result';
  return null;
}

const initialBudget = {
  limit: 2, a: 'none', b: 'none', aObservedFree: -1, bObservedFree: -1,
};
const cost = 2;
const held = (value) => ['reserved', 'dispatched', 'unknown'].includes(value) ? cost : 0;
const settled = (value) => value === 'settled' ? cost : 0;
function used(state) { return held(state.a) + held(state.b) + settled(state.a) + settled(state.b); }

function budgetTransitions(mutation = '') {
  return function* (state) {
    for (const id of ['a', 'b']) {
      const observedKey = `${id}ObservedFree`;
      if (state[id] === 'none' && state[observedKey] < 0) {
        yield [`${id}:read_free`, { ...state, [observedKey]: state.limit - used(state) }];
      }
      const free = mutation === 'split_check_reserve' ? state[observedKey] : state.limit - used(state);
      if (state[id] === 'none' && state[observedKey] >= 0 && free >= cost) {
        yield [`${id}:reserve_commit`, { ...state, [id]: 'reserved' }];
      }
      if (state[id] === 'reserved') {
        yield [`${id}:send_commit`, { ...state, [id]: 'dispatched' }];
        yield [`${id}:release_unsent`, { ...state, [id]: 'released' }];
      }
      if (state[id] === 'dispatched') {
        yield [`${id}:outcome_unknown`, { ...state, [id]: 'unknown' }];
        yield [`${id}:confirm_success`, { ...state, [id]: 'settled' }];
      }
      if (state[id] === 'unknown') {
        yield [`${id}:reconcile_success`, { ...state, [id]: 'settled' }];
        yield [`${id}:reconcile_failure`, { ...state, [id]: 'released' }];
      }
    }
  };
}

function budgetInvariant(state) {
  if (used(state) > state.limit) return 'concurrent reservations exceeded parent budget';
  return null;
}

const execution = explore(initialExecution, executionTransitions(), executionInvariant);
const budget = explore(initialBudget, budgetTransitions(), budgetInvariant);
const mutationResults = {};
for (const mutation of ['omit_send_fence', 'resend_unknown', 'omit_candidate_unique', 'omit_application_recheck']) {
  mutationResults[mutation] = explore(initialExecution, executionTransitions(mutation), executionInvariant);
}
mutationResults.split_check_reserve = explore(initialBudget, budgetTransitions('split_check_reserve'), budgetInvariant);

// Existence witnesses: accepted late physical send and retained old-epoch receipt
// are deliberate, to avoid claiming cancellation or fencing retracts a network send.
const existenceWitnesses = {};
for (const property of ['physicalSendAfterCancel', 'oldEpochReceipt']) {
  const witness = explore(initialExecution, executionTransitions(), (state) => state[property] ? property : null);
  existenceWitnesses[property] = { reachable: !witness.safe, trace: witness.trace };
}

const pass = execution.safe && budget.safe &&
  Object.values(mutationResults).every((result) => !result.safe) &&
  Object.values(existenceWitnesses).every((result) => result.reachable);
console.log(JSON.stringify({
  model: 'orafo-design-protocol-v2',
  scope: 'Finite abstraction only: one effect, two epochs, one concurrent source edit, two budget consumers',
  notVerified: ['production code', 'real database isolation', 'Temporal execution', 'network delivery',
    'provider idempotency', 'privacy deletion', 'liveness under failures'],
  execution, budget, mutationResults, existenceWitnesses, pass,
}, null, 2));
if (!pass) throw new Error('Design model did not satisfy its stated checks');
