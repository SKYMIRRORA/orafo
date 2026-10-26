import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { createHash } from 'node:crypto';
const dir = path.resolve(process.argv[2]), raw = await fs.readFile(path.join(dir, 'raw.json'));
const report = JSON.parse(raw), terminal = JSON.parse(await fs.readFile(path.join(dir, 'terminal.json'), 'utf8'));
const expected = JSON.parse(await fs.readFile(path.join(dir, 'context/fixtures/manifest.json'), 'utf8'));
assert.equal(terminal.dockerClient, 0); assert.equal(terminal.process.ExitCode, 0); assert.equal(terminal.process.Running, false);
assert.equal(report.technicalProbeOnly, true); assert.equal(report.productionEligible, false); assert.equal(report.rootfsDrift, false);
assert.ok(report.remainingRuntime === null || Array.isArray(report.remainingRuntime) && report.remainingRuntime.length === 0);
assert.equal(report.results.length, expected.length + 6);
const rows = new Map(report.results.map(row => [row.name, row])); assert.equal(rows.size, report.results.length);
for (const row of rows.values()) {
  assert.equal(row.terminationProven, true, row.name); assert.deepEqual(row.dropped, [0, 0], row.name);
  assert.equal(row.limits['memory.max'], '402653184'); assert.equal(row.limits['memory.swap.max'], '0'); assert.equal(row.limits['cpu.max'], '100000 100000'); assert.equal(row.limits['pids.max'], '64');
}
for (const test of expected) {
  const row = rows.get(test.name); assert.equal(row.result?.state, test.expected, test.name); assert.equal(row.result.productionEligible, false); assert.equal(row.watchdogFired, false); assert.ok(row.runtimeMs < 2500, test.name);
  assert.equal(row.exitCode, test.expected === 'candidate' ? 0 : 2, test.name);
}
assert.equal(rows.get('simple-text').result.text, 'Chapter One\nA plain line with spaces.');
assert.equal(rows.get('simple-text').result.text, rows.get('unknown-catalog').result.text);
assert.equal(rows.get('unknown-operator').result.code, 'document_diagnostic');
assert.ok(rows.get('unknown-operator').result.diagnosticBytes > 0);
assert.equal(rows.get('resource-engine-smoke').exitCode, 0); assert.equal(rows.get('resource-engine-smoke').result.pages, 1);
assert.equal(rows.get('resource-engine-smoke').result.nodeVersion, 'v24.21.0');
assert.deepEqual(rows.get('resource-engine-smoke').result.strings, ['Chapter One', 'A plain line with spaces.']);
assert.equal(rows.get('resource-isolation').exitCode, 0); assert.ok(Object.values(rows.get('resource-isolation').result).every(value => value === true));
const cpu = rows.get('resource-cpu'); assert.equal(cpu.exitCode, 137); assert.equal(cpu.watchdogFired, false); assert.ok(cpu.runtimeMs < 2000);
const memory = rows.get('resource-memory'); assert.equal(memory.exitCode, 137); assert.equal(memory.watchdogFired, false); assert.match(memory.limits['memory.events'], /oom_kill [1-9][0-9]*/);
const cancel = rows.get('resource-cancel'); assert.equal(cancel.cancelled, true); assert.equal(cancel.watchdogFired, false); assert.ok(cancel.runtimeMs < 1000);
const wall = rows.get('resource-wall'); assert.equal(wall.watchdogFired, true); assert.equal(wall.exitCode, 137); assert.ok(wall.runtimeMs >= 2450 && wall.runtimeMs + wall.cleanupMs < 3000);
assert.equal(report.parentDeath.exitCode, 137); assert.equal(report.parentDeath.watchdogFired, true); assert.equal(report.parentDeath.terminationProven, true); assert.ok(report.parentDeath.wallMs < 3000);
const summary = { productionEligible: false, technicalChecksPassed: true, rawGrammarCounterexampleConfirmed: true, pdfSamples: expected.length, candidateSamples: expected.filter(row => row.expected === 'candidate').length, rejectedSamples: expected.filter(row => row.expected === 'rejected').length, resourceChallenges: 6, parentDeath: report.parentDeath, rootfsSHA256: report.rootfsSHA256, runtimeSHA256: report.runscBinarySHA256, rawSHA256: createHash('sha256').update(raw).digest('hex') };
await fs.writeFile(path.join(dir, 'verified-summary.json'), JSON.stringify(summary, null, 2) + '\n');
console.log(JSON.stringify(summary, null, 2));
