import test from 'node:test';
import assert from 'node:assert/strict';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { operations } from '../packages/cli/src/catalog.mjs';
import { assertStreamingContracts, installedPackageBytes, packageCheckOptions, streamingOperationIds } from './check-cli-package.mjs';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const streams = operations.filter(item => Object.values(item.responses).some(response => response?.content?.['text/event-stream']));
const fixture = () => ({coverage: {streaming: {bounded: true, operations: streams.map(item => item.operationId)}}, operations: structuredClone(streams)});
const runtime = value => value.operations.find(item => item.operationId === 'get.runtime.runs.by-runID.events');
const project = value => value.operations.find(item => item.operationId === 'get.projects.by-projectID.events');
const collaboration = value => value.operations.find(item => item.operationId === 'get.projects.by-projectID.collaboration.events');

test('package checker accepts all three exact bundled SSE contracts, including runtime JSON mode', () => {
  const value = fixture();
  assert.equal(streams.length, 3);
  assert.equal(streamingOperationIds.length, 3);
  assertStreamingContracts(value.coverage, value.operations);
});
for (const [name, mutate] of [
  ['the former two-stream subset', value => {value.coverage.streaming.operations.pop(); value.operations.pop();}],
  ['an extra stream', value => {value.coverage.streaming.operations.push('get.unreviewed.events');}],
  ['a duplicate ID in a three-item list', value => {value.coverage.streaming.operations[1] = value.coverage.streaming.operations[0];}],
  ['unbounded coverage', value => {value.coverage.streaming.bounded = false;}],
  ['a mutation method', value => {runtime(value).method = 'POST';}],
  ['a different runtime route', value => {runtime(value).path = '/api/v1/runs/{runID}/events';}],
  ['a missing required scoped identity', value => {runtime(value).parameters.find(item => item.in === 'path').required = false;}],
  ['a numeric durable project cursor', value => {project(value).parameters.find(item => item.name === 'cursor').schema.type = 'integer';}],
  ['a missing project resume header', value => {project(value).parameters = project(value).parameters.filter(item => item.in !== 'header');}],
  ['an invented collaboration cursor', value => {collaboration(value).parameters.push({in: 'query', name: 'cursor', schema: {type: 'string'}});}],
  ['an unscoped collaboration branch', value => {collaboration(value).parameters.find(item => item.name === 'branchId').schema.format = 'anything';}],
  ['an unsupported runtime stream selector', value => {runtime(value).parameters.find(item => item.name === 'stream').schema.enum = ['yes'];}],
  ['a changed runtime resume type', value => {runtime(value).parameters.find(item => item.name === 'Last-Event-ID').schema.type = 'string';}],
  ['missing runtime JSON compatibility', value => {delete runtime(value).responses['200'].content['application/json'];}],
  ['missing SSE content', value => {delete runtime(value).responses['200'].content['text/event-stream'];}],
  ['a changed JSON events envelope', value => {runtime(value).responses['200'].content['application/json'].schema.required = ['events'];}],
  ['an absent permission failure boundary', value => {delete runtime(value).responses['403'];}],
]) test('package checker rejects ' + name, () => {const value = fixture(); mutate(value); assert.throws(() => assertStreamingContracts(value.coverage, value.operations));});

const artifactArguments = () => ['--source-root', join(dirname(root), 'frozen-c2'), '--archive', join(dirname(root), 'original-c2.tgz'), '--archive-sha256', 'a'.repeat(64), '--evidence-root', join(dirname(root), 'checker-evidence')];
test('default package check remains local packing; explicit artifact mode binds separate input and output', () => {
  const defaults = packageCheckOptions([]);
  assert.equal(defaults.sourceRoot, root);
  assert.equal(defaults.archive, undefined);
  const selected = packageCheckOptions(artifactArguments());
  assert.equal(selected.archiveSHA256, 'a'.repeat(64));
  assert.equal(selected.sourceRoot, join(dirname(root), 'frozen-c2'));
});
for (const [name, mutate] of [
  ['unknown flag', args => [...args, '--waive-streams', 'true']],
  ['duplicate option', args => [...args, '--archive', join(dirname(root), 'other.tgz')]],
  ['missing artifact hash', args => args.filter((_, index) => index !== 4 && index !== 5)],
  ['relative source', args => {args[1] = 'relative'; return args;}],
  ['relative archive', args => {args[3] = 'relative.tgz'; return args;}],
  ['invalid archive hash', args => {args[5] = 'wrong'; return args;}],
  ['output inside frozen source', args => {args[7] = join(args[1], '.local/evidence'); return args;}],
]) test('package checker rejects artifact selection with ' + name, () => assert.throws(() => packageCheckOptions(mutate(artifactArguments()))));

test('only npm declared-bin hashbang normalization is allowed, preserving every other byte', () => {
  const bytes = Buffer.from('#!/usr/bin/env node\r\nconsole.log("source");\r\n');
  const pkg = {bin: {orafo: './bin/orafo.mjs'}};
  assert.deepEqual(installedPackageBytes('bin/orafo.mjs', bytes, pkg), Buffer.from('#!/usr/bin/env node\nconsole.log("source");\r\n'));
  assert.deepEqual(installedPackageBytes('src/source.mjs', bytes, pkg), bytes);
  assert.notDeepEqual(installedPackageBytes('bin/orafo.mjs', bytes, pkg), Buffer.from('#!/usr/bin/env node\nconsole.log("source");\n'));
  assert.deepEqual(installedPackageBytes('bin/orafo.mjs', Buffer.from('no hashbang\r\n'), pkg), Buffer.from('no hashbang\r\n'));
});
