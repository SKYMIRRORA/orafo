#!/usr/bin/env node
import { realpathSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { apiOrigin, createDeliveryServer, deliveryStatus, DeliveryError, prepareRelease, publishRelease } from './lib/frontend-delivery.mjs';

const USAGE = [
  'Explicit local frontend delivery. Does not merge code, run builds, or restart services.',
  '  prepare --root ABS --dist ABS --api http://127.0.0.1:8790 --source REVISION [--label TEXT]',
  '  status  --root ABS [--api http://127.0.0.1:8790]',
  '  publish --root ABS --release SHA256 --expected SHA256|none --api http://127.0.0.1:8790',
  '  serve   --root ABS --port PORT --api http://127.0.0.1:8790 [--host 127.0.0.1] [--dev-credentials ABS]',
  'Use status.currentDigest as --expected. Runtime files belong outside source control.',
].join('\n');

export function parseArguments(argv) {
  const [command, ...args] = argv;
  if (!['prepare', 'status', 'publish', 'serve'].includes(command)) throw new DeliveryError('USAGE', USAGE);
  const allowed = {
    prepare: ['root', 'dist', 'api', 'source', 'label'],
    status: ['root', 'api'],
    publish: ['root', 'release', 'expected', 'api'],
    serve: ['root', 'port', 'api', 'host', 'dev-credentials'],
  };
  const options = {};
  for (let index = 0; index < args.length; index += 2) {
    const flag = args[index];
    const value = args[index + 1];
    if (!flag?.startsWith('--') || !allowed[command].includes(flag.slice(2)) || !value || value.startsWith('--') || Object.hasOwn(options, flag.slice(2))) throw new DeliveryError('USAGE', 'Unknown, duplicate, or incomplete argument\n' + USAGE);
    options[flag.slice(2)] = value;
  }
  const required = { prepare: ['root', 'dist', 'api', 'source'], status: ['root'], publish: ['root', 'release', 'expected', 'api'], serve: ['root', 'port', 'api'] };
  if (required[command].some(key => !options[key])) throw new DeliveryError('USAGE', 'Missing required argument\n' + USAGE);
  if (!path.isAbsolute(options.root)) throw new DeliveryError('INVALID_PATH', '--root must be absolute');
  if (options.api) apiOrigin(options.api);
  if (command === 'serve') {
    if (!/^[0-9]+$/.test(options.port) || Number(options.port) < 1 || Number(options.port) > 65535) throw new DeliveryError('INVALID_PORT', '--port must be between 1 and 65535');
    options.port = Number(options.port);
    if (options.host) options.host = options.host.replace(/^\[|\]$/g, '');
    options.credentialPath = options['dev-credentials'];
    delete options['dev-credentials'];
  }
  return { command, options };
}

export async function main(argv = process.argv.slice(2)) {
  const { command, options } = parseArguments(argv);
  if (command === 'serve') {
    // Complete fallible metadata/network reads before taking the public port.
    const status = await deliveryStatus(options);
    const server = await createDeliveryServer(options);
    await new Promise((resolve, reject) => {
      server.once('error', reject);
      server.listen(options.port, options.host ?? '127.0.0.1', () => { server.off('error', reject); resolve(); });
    });
    try {
      const host = options.host ?? '127.0.0.1';
      process.stdout.write(JSON.stringify({ serving: true, origin: 'http://' + (host.includes(':') ? '[' + host + ']' : host) + ':' + options.port, ...status }) + '\n');
    } catch (error) {
      server.closeAllConnections();
      await new Promise(resolve => server.close(resolve));
      throw error;
    }
    for (const signal of ['SIGINT', 'SIGTERM']) process.once(signal, () => server.close(() => { process.exitCode = 0; }));
    return server;
  }
  const result = await ({ prepare: prepareRelease, status: deliveryStatus, publish: publishRelease }[command])(options);
  process.stdout.write(JSON.stringify(result, null, 2) + '\n');
  return result;
}

const invoked = process.argv[1] ? realpathSync(process.argv[1]) : '';
if (invoked && invoked === realpathSync(fileURLToPath(import.meta.url))) {
  main().catch(error => {
    process.stderr.write(JSON.stringify({ ok: false, code: error.code ?? 'DELIVERY_FAILED', message: error instanceof DeliveryError ? error.message : 'Frontend delivery failed; inspect the local files and current status before retrying' }) + '\n');
    process.exitCode = 1;
  });
}
