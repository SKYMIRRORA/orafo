import { access } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { preview } from 'vite';

const root = fileURLToPath(new URL('..', import.meta.url));
const outDir = process.env.ORAFO_HELP_DIST
  ? path.resolve(process.env.ORAFO_HELP_DIST)
  : path.join(root, 'web/dist');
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
    port: 5287,
    strictPort: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:1', changeOrigin: true },
      '/__orafo': { target: 'http://127.0.0.1:1', changeOrigin: true },
    },
  },
});
