import test from 'node:test';
import assert from 'node:assert/strict';
import { verifyContainerNetworks, verifyCleanRuntimeMetadata } from './docker-runtime-validation.mjs';
const pins = [{ name: 'main', id: '1'.repeat(64) }, { name: 'python', id: '2'.repeat(64) }, { name: 'webread', id: '3'.repeat(64) }];
const fresh = pins.map(entry => ({ Id: entry.id, Name: entry.name }));
function container(stage = 'created') { return { Id: 'a'.repeat(64), State: { Status: stage, Running: stage === 'running', StartedAt: stage === 'created' ? '0001-01-01T00:00:00Z' : '2026-10-24T14:43:50.134526819Z', FinishedAt: stage === 'exited' ? '2026-10-24T14:45:00Z' : '0001-01-01T00:00:00Z' }, HostConfig: { NetworkMode: 'main' }, NetworkSettings: { Networks: Object.fromEntries(pins.map(entry => [entry.name, { NetworkID: stage === 'running' ? entry.id : '' }])) } }; }
test('created state accepts blank endpoint IDs only with exact fresh network authority', () => { const result = verifyContainerNetworks(container(), pins, fresh, 'created'); assert.equal(result.endpointIDsVerified, false); assert.equal(result.originalContainerStartAuthorized, false); });
test('running state requires every actual endpoint ID', () => { assert.equal(verifyContainerNetworks(container('running'), pins, fresh, 'running').endpointIDsVerified, true); });
test('exited state permits unallocated endpoints with exact fresh authority and previous start', () => { assert.equal(verifyContainerNetworks(container('exited'), pins, fresh, 'exited').stage, 'exited'); });
for (const [name, mutate, stage = 'created'] of [
  ['running empty IDs remain rejected', value => { value.NetworkSettings.Networks.python.NetworkID = ''; }, 'running'],
  ['wrong populated ID rejected before start', value => { value.NetworkSettings.Networks.python.NetworkID = 'f'.repeat(64); }],
  ['unknown stage rejected', () => {}, 'paused'],
  ['wrong primary NetworkMode', value => { value.HostConfig.NetworkMode = 'other'; }],
  ['additional network name', value => { value.NetworkSettings.Networks.extra = { NetworkID: '' }; }],
  ['missing network name', value => { delete value.NetworkSettings.Networks.webread; }],
  ['created container already started', value => { value.State.StartedAt = '2026-10-24T14:00:00Z'; }],
  ['created container has prior finish', value => { value.State.FinishedAt = '2026-10-24T14:00:00Z'; }],
  ['state mismatch', value => { value.State.Status = 'running'; }],
  ['running flag mismatch', value => { value.State.Running = true; }],
  ['missing endpoint identity', value => { delete value.NetworkSettings.Networks.main.NetworkID; }],
  ['exited requires previous start', value => { value.State.StartedAt = '0001-01-01T00:00:00Z'; }, 'exited'],
]) test(name, () => { const value = container(stage); mutate(value); assert.throws(() => verifyContainerNetworks(value, pins, fresh, stage)); });
test('same name with changed fresh ID is rejected', () => { const changed = structuredClone(fresh); changed[0].Id = 'f'.repeat(64); assert.throws(() => verifyContainerNetworks(container(), pins, changed, 'created')); });
test('same fresh ID with renamed network is rejected', () => { const changed = structuredClone(fresh); changed[0].Name = 'other'; assert.throws(() => verifyContainerNetworks(container(), pins, changed, 'created')); });
test('duplicate network inspections cannot satisfy the pin set', () => assert.throws(() => verifyContainerNetworks(container(), pins, [fresh[0], fresh[0], fresh[2]], 'created')));
const clean = () => ({ Os: 'linux', Architecture: 'amd64', Config: { Env: ['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin'], WorkingDir: '/' } });
test('scratch-derived metadata accepts only the standard Linux PATH', () => assert.equal(verifyCleanRuntimeMetadata(clean()).inheritedPorts, 0));
for (const [field, value] of [['ExposedPorts', { '8908/tcp': {} }], ['Labels', { 'desktop.docker.io/ports/8908/tcp': '127.0.0.1:8908' }], ['Env', ['OLD_RUNTIME_SECRET=synthetic-only']], ['Cmd', ['old-shell']], ['Entrypoint', ['/old-executable']], ['OnBuild', ['RUN old']], ['Volumes', { '/old': {} }], ['Healthcheck', { Test: ['CMD', 'old'] }]]) test('reject inherited image ' + field, () => { const image = clean(); image.Config[field] = value; assert.throws(() => verifyCleanRuntimeMetadata(image)); });
