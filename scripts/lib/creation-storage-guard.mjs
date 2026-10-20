// Startup policy only. Callers own commands and environment values.
import path from 'node:path';

export const creationVolume = 'orafo-creation-chain-20261018-pg';
export const creationOwnerLabel = ['orafo.creation-chain', '20261018'];
export const creationVolumeOwnerLabel = ['orafo.creation-chain.volume-owner', 'orafo-creation-chain-20261018'];
const markers = ['prepared.json', 'processes.json', 'runtime-env.json', 'acceptance-checkpoint.json', path.join('live', 'acceptance-checkpoint.json'), path.join('live', 'prepared.json'), path.join('live', 'processes.json')];
export function hasCreationHistory(directories, exists) {
  return directories.some(directory => markers.some(marker => exists(path.join(directory, marker))));
}
export function assertCreationStorage(info) {
  if (info?.Config?.Labels?.[creationOwnerLabel[0]] !== creationOwnerLabel[1]) throw new Error('PostgreSQL ownership does not match; no service changed');
  const tmpfs = Object.keys(info.HostConfig?.Tmpfs ?? {});
  if (tmpfs.some(p => p === '/var/lib/postgresql' || p.startsWith('/var/lib/postgresql/'))) throw new Error('Legacy PostgreSQL uses volatile tmpfs; recovery evidence is required, never start or recreate it');
  if (info.State?.Running !== true || info.State?.Paused || info.State?.Restarting) throw new Error('Owned PostgreSQL is stopped or unavailable; explicit owner recovery is required, no automatic start');
  const owned = info.Mounts?.filter(m => m.Type === 'volume' && m.Name === creationVolume && m.Destination === '/var/lib/postgresql' && m.RW === true) ?? [];
  if (owned.length !== 1) throw new Error('PostgreSQL must use its exact writable owned durable volume; no service changed');
  if (!['postgres:18.6-alpine', 'docker.io/library/postgres:18.6-alpine'].includes(info.Config?.Image)) throw new Error('PostgreSQL image is not the verified PG18.6 image; refusing to guess its data directory');
  // Read only the public path key, never print the complete environment. The
  // official image includes PGDATA in Config.Env; its absence is not "empty".
  const values = (Array.isArray(info.Config?.Env) ? info.Config.Env : []).filter(value => typeof value === 'string' && value.startsWith('PGDATA=')).map(value => value.slice('PGDATA='.length));
  const data = values[0];
  const cleanPath = value => typeof value === 'string' && value.startsWith('/') && !/[\\\x00\r\n]/.test(value) && !value.split('/').some(part => part === '.' || part === '..') && path.posix.normalize(value) === value;
  const contains = (parent, child) => parent === '/' ? child.startsWith('/') : child === parent || child.startsWith(parent + '/');
  if (values.length !== 1 || !cleanPath(data) || !contains('/var/lib/postgresql', data)) throw new Error('PostgreSQL PGDATA is missing, ambiguous or outside its owned durable volume');
  for (const mount of info.Mounts) {
    if (mount === owned[0]) continue;
    if (!cleanPath(mount.Destination) || contains(mount.Destination, data) || contains(data, mount.Destination)) throw new Error('Another mount covers the PostgreSQL data directory; refusing initialization');
  }
  if (tmpfs.some(destination => !cleanPath(destination) || contains(destination, data) || contains(data, destination))) throw new Error('A tmpfs covers the PostgreSQL data directory; refusing initialization');
}
export function assertCreationVolume(info) {
  if (info?.Name !== creationVolume || info.Labels?.[creationOwnerLabel[0]] !== creationOwnerLabel[1] || info.Labels?.[creationVolumeOwnerLabel[0]] !== creationVolumeOwnerLabel[1]) throw new Error('PostgreSQL volume ownership does not match; refusing reuse');
}
export function assertMissingDatabaseMayBeCreated({ found, historicalMetadata, namespaceExists }) {
  if (found !== '' && found !== '1') throw new Error('Database lookup was ambiguous; refusing initialization');
  if (found !== '1' && (historicalMetadata || namespaceExists)) throw new Error('Historical acceptance exists but its database is missing; no database/namespace/manifest was created');
}
export function dockerObjectMissing(result) {
  return result.status !== 0 && /no such (?:object|container|volume)/i.test(`${result.stderr ?? ''}`);
}
export function namespaceExists(result) {
  if (result.status === 0) return true;
  if (/namespace(?:notfound|[^\r\n]*not found)|notfound[^\r\n]*namespace/i.test(`${result.stderr ?? ''}\n${result.stdout ?? ''}`)) return false;
  throw new Error('Temporal namespace status is unavailable; refusing fresh initialization');
}
