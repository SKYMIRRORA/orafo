const idPattern = /^[a-f0-9]{64}$/;
const zeroTime = value => typeof value === 'string' && /^0001-01-01T00:00:00(?:\.0+)?Z$/.test(value);
const ownKeys = value => value && typeof value === 'object' ? Object.keys(value).sort() : [];
const sameKeys = (left, right) => JSON.stringify(ownKeys(left)) === JSON.stringify(ownKeys(right));

/** Pure authority check only. It never creates, connects, starts or resumes a container. */
export function verifyContainerNetworks(container, expected, inspectedNetworks, stage) {
  if (!['created', 'running', 'exited'].includes(stage)) throw Error('Explicit supported container validation stage required');
  if (!Array.isArray(expected) || expected.length === 0 || expected.some(entry => !entry?.name || !idPattern.test(entry.id)) || new Set(expected.map(entry => entry.name)).size !== expected.length || new Set(expected.map(entry => entry.id)).size !== expected.length) throw Error('Pinned network authority is invalid or duplicated');
  const state = container?.State;
  if (!idPattern.test(container?.Id) || state?.Status !== stage || state.Running !== (stage === 'running')) throw Error('Container state does not match explicit validation stage');
  if (stage === 'created' && (!zeroTime(state.StartedAt) || !zeroTime(state.FinishedAt))) throw Error('Created container was already started or its history is uncertain');
  if (stage === 'exited' && (typeof state.StartedAt !== 'string' || zeroTime(state.StartedAt) || !Number.isFinite(Date.parse(state.StartedAt)))) throw Error('Exited container lacks a previous original start');
  if (container.HostConfig?.NetworkMode !== expected[0].name) throw Error('Container primary NetworkMode differs');
  const actual = container.NetworkSettings?.Networks;
  if (!sameKeys(actual, Object.fromEntries(expected.map(entry => [entry.name, true])))) throw Error('Container declared network set differs');
  if (!Array.isArray(inspectedNetworks) || inspectedNetworks.length !== expected.length || new Set(inspectedNetworks.map(entry => entry?.Id)).size !== expected.length) throw Error('Fresh network inspections are incomplete or duplicated');
  for (const pinned of expected) {
    const network = inspectedNetworks.find(entry => entry?.Id === pinned.id);
    if (!network || network.Name !== pinned.name) throw Error('Fresh network name/ID authority changed');
    const endpointId = actual[pinned.name]?.NetworkID;
    if (typeof endpointId !== 'string' || endpointId !== pinned.id && !(stage !== 'running' && endpointId === '')) throw Error('Container endpoint network ID differs for validation stage');
  }
  return { containerId: container.Id, stage, networkCount: expected.length, endpointIDsVerified: stage === 'running', originalContainerStartAuthorized: false };
}

export function verifyCleanRuntimeMetadata(image) {
  const config = image?.Config;
  if (!config || image.Os !== 'linux' || image.Architecture !== 'amd64') throw Error('Clean runtime platform differs');
  for (const key of ['ExposedPorts', 'Labels', 'Volumes']) if (ownKeys(config[key]).length) throw Error('Runtime contains inherited metadata: ' + key);
  for (const key of ['Cmd', 'Entrypoint', 'OnBuild']) if (config[key] != null && (!Array.isArray(config[key]) || config[key].length)) throw Error('Runtime contains inherited command metadata: ' + key);
  if (config.Healthcheck != null || config.User && config.User !== '' || config.WorkingDir && config.WorkingDir !== '/') throw Error('Runtime inherited health/user/workdir configuration');
  const environment = config.Env ?? [];
  if (!Array.isArray(environment) || environment.length > 1 || environment.length === 1 && environment[0] !== 'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin') throw Error('Runtime contains inherited environment');
  return { inheritedPorts: 0, inheritedLabels: 0, inheritedCommands: 0, environmentOnlyStandardLinuxPath: environment.length === 1 };
}
