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
