import test from 'node:test';
import assert from 'node:assert/strict';
import { isolatedEnvironment, validateArguments, assertOwnedContainer, assertOwnedNetwork } from './verify-contact-auth-synthetic.mjs';

test('synthetic subprocess environment excludes live providers, proxy and overlays', () => {
  const env = isolatedEnvironment({ PATH: '/tools', SystemRoot: 'C:\\Windows', ORAFO_AUTH_SMS_URL: 'https://real.invalid', ORAFO_AUTH_OTP_SECRET: 'private', ORAFO_TTS_API_KEY: 'private', OPENAI_API_KEY: 'private', HTTPS_PROXY: 'https://proxy.invalid', NODE_OPTIONS: '--require=evil', GOFLAGS: '-overlay=private.json', DOCKER_HOST: 'ssh://remote.invalid' });
  assert.deepEqual(env, { PATH: '/tools', SystemRoot: 'C:\\Windows' });
});

test('synthetic arguments never authorize external origin or publication host', () => {
  assert.deepEqual(validateArguments(['--serve', '--api-port=8849']), { serve: true, apiPort: '8849', uiOrigin: 'http://contact-auth.localhost:5351', cleanup: '' });
  for (const args of [['--api-port=0'], ['--api-port=65536'], ['--api-port=0.0.0.0:8849'], ['--ui-origin=https://external.invalid'], ['--cleanup=x', '--serve']]) assert.throws(() => validateArguments(args));
});

const expected = { runId: '0123456789abcdef01234567', containerId: 'a'.repeat(64), containerName: 'owned-pg', networkId: 'b'.repeat(64), networkName: 'owned-network' };
const labels = { 'orafo.owner': 'orafo-contact-auth-synthetic-v1', 'orafo.synthetic-run': expected.runId };
const container = () => ({ Id: expected.containerId, Name: '/owned-pg', Config: { Labels: { ...labels } }, HostConfig: { NetworkMode: expected.networkName }, NetworkSettings: { Networks: { [expected.networkName]: { NetworkID: expected.networkId } } } });
const network = () => ({ Id: expected.networkId, Name: expected.networkName, Internal: true, Labels: { ...labels }, Containers: { [expected.containerId]: {} } });

test('cleanup authority rejects replacement containers and additional networks', () => {
  assert.doesNotThrow(() => assertOwnedContainer(container(), expected));
  for (const mutate of [value => { value.Id = 'c'.repeat(64); }, value => { value.Config.Labels['orafo.synthetic-run'] = 'another-run'; }, value => { value.NetworkSettings.Networks.production = {}; }, value => { value.HostConfig.NetworkMode = 'host'; }]) { const value = container(); mutate(value); assert.throws(() => assertOwnedContainer(value, expected)); }
});

test('cleanup authority rejects network egress and other participants', () => {
  assert.doesNotThrow(() => assertOwnedNetwork(network(), expected));
  for (const mutate of [value => { value.Internal = false; }, value => { value.Containers['c'.repeat(64)] = {}; }, value => { value.Labels['orafo.owner'] = 'someone-else'; }]) { const value = network(); mutate(value); assert.throws(() => assertOwnedNetwork(value, expected)); }
});
