import test from 'node:test';
import assert from 'node:assert/strict';
import { assertDockerAuthority, captureDockerAuthority, pinCleanupDocker, pinnedDockerArguments } from './verify-contact-auth-synthetic.mjs';

const authority = { version: 1, context: 'desktop-linux', endpoint: 'npipe:////./pipe/dockerDesktopLinuxEngine', engineID: 'a'.repeat(64) };
test('cleanup refuses a changed context, endpoint or replaced engine before looking for resources', () => {
  assert.doesNotThrow(() => assertDockerAuthority(authority, { ...authority }));
  for (const delta of [{ context: 'other-local' }, { endpoint: 'unix:///var/run/docker.sock' }, { engineID: 'b'.repeat(64) }]) {
    assert.throws(() => pinCleanupDocker({ docker: authority }, () => ({ ...authority, ...delta })), /changed/);
  }
  assert.throws(() => pinCleanupDocker({}, () => authority), /recorded local/);
});
test('verified Docker commands pin their context instead of following later global selection', () => {
  pinCleanupDocker({ docker: authority }, () => ({ ...authority }));
  assert.deepEqual(pinnedDockerArguments(['container', 'inspect', 'fixture-id']), ['--context', 'desktop-linux', 'container', 'inspect', 'fixture-id']);
});
test('capture verifies local endpoints and reads the ID from the explicit context', () => {
  const calls = [];
  const run = (binary, args) => {
    assert.equal(binary, 'docker'); calls.push(args);
    if (args[0] === 'context' && args[1] === 'show') return authority.context;
    if (args[0] === 'context') return JSON.stringify(authority.endpoint);
    return authority.engineID;
  };
  assert.deepEqual(captureDockerAuthority(run), authority);
  assert.deepEqual(calls[2], ['--context', authority.context, 'info', '--format', '{{.ID}}']);
  for (const endpoint of ['ssh://remote.invalid', 'tcp://127.0.0.1:2375', 'npipe:////remote/pipe/docker_engine']) {
    assert.throws(() => captureDockerAuthority((binary, args) => args[1] === 'show' ? 'fixture' : JSON.stringify(endpoint)), /remote endpoints/);
  }
});
