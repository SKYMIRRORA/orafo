import { access } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { preview } from 'vite';

const root = fileURLToPath(new URL('..', import.meta.url));
const portValue = process.env.ORAFO_HELP_PORT ?? '5287';
if (!/^[1-9]\d{0,4}$/.test(portValue) || Number(portValue) > 65535) throw new Error('ORAFO_HELP_PORT must be an integer from 1 to 65535.');
const port = Number(portValue);
if (!process.env.ORAFO_HELP_DIST) throw new Error('Set ORAFO_HELP_DIST to the frozen candidate before running help UI tests.');
const outDir = path.resolve(process.env.ORAFO_HELP_DIST);
await access(path.join(outDir, 'index.html'));

// Keep this preview independent of workstation env files, dev-login plugins and
// live APIs. The browser fixture supplies the explicitly permitted reads.
await preview({
  configFile: false,
  envFile: false,
  root: path.join(root, 'web'),
  publicDir: false,
  appType: 'spa',
  build: { outDir },
  preview: {
    host: '127.0.0.1',
    port,
    strictPort: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:1', changeOrigin: true },
      '/__orafo': { target: 'http://127.0.0.1:1', changeOrigin: true },
    },
  },
});
