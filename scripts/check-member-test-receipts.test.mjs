import test from 'node:test';
import assert from 'node:assert/strict';
import { memberTests, verifyMemberTestReceipts } from './check-member-test-receipts.mjs';

const passes = kind => memberTests[kind].map(value => { const [Package, Test] = value.split('::'); return { Package, Test, Action: 'pass' }; });
test('every member receipt group requires every exact package and test once', () => {
  for (const kind of Object.keys(memberTests)) {
    const rows = passes(kind);
    assert.equal(verifyMemberTestReceipts(kind, rows).passedTopLevel, rows.length);
    for (const invalid of [rows.slice(1), [...rows, rows[0]], rows.map((row, i) => i ? row : { ...row, Package: 'other/package' }), [...rows, { Action: 'skip', Test: 'child' }], [...rows, { Action: 'fail' }]]) assert.throws(() => verifyMemberTestReceipts(kind, invalid));
  }
});

test('new mandatory groups retain exact static counts and original core group sizes', () => {
  for (const [kind, count] of Object.entries({ pure: 5, postgres: 6, live: 1, billing: 21, decision: 10, controls: 12, diagnostics: 10, 'message-pagination': 7 })) {
    assert.equal(memberTests[kind].length, count);
    assert.equal(new Set(memberTests[kind]).size, count);
    for (const name of memberTests[kind]) assert.match(name, /^orafo\/(?:internal\/[a-z]+|cmd\/api)::Test[A-Za-z0-9]+$/);
  }
  assert.equal(memberTests.diagnostics.filter(name => name.startsWith('orafo/cmd/api::')).length, 3);
});

test('child passes cannot replace a missing top-level test or hide any skipped or failed receipt', () => {
  for (const kind of ['controls', 'diagnostics', 'message-pagination']) {
    const rows = passes(kind), child = { ...rows[0], Test: rows[0].Test + '/positive' };
    assert.throws(() => verifyMemberTestReceipts(kind, [child, ...rows.slice(1)]));
    assert.throws(() => verifyMemberTestReceipts(kind, [...rows, { ...child, Action: 'skip' }]));
    assert.throws(() => verifyMemberTestReceipts(kind, [...rows, { ...child, Action: 'fail' }]));
    assert.throws(() => verifyMemberTestReceipts(kind, [...rows, { ...rows[0], Test: 'TestUnexpectedPassingGate' }]));
    assert.equal(verifyMemberTestReceipts(kind, [...rows, child]).passedIncludingChildren, rows.length + 1);
  }
  assert.throws(() => verifyMemberTestReceipts('unregistered', []));
});
