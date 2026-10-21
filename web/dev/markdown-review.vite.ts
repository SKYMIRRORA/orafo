import path from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

const webRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

// Standalone reading fixtures: no API proxy or automatic session middleware.
export default defineConfig({
 root: webRoot,
 appType: 'mpa',
 plugins: [react()],
 cacheDir: path.resolve(webRoot, '../.local/markdown-review-v3-cache'),
 resolve: { alias: { '@': webRoot } },
 server: {
  host: '127.0.0.1', port: 5208, strictPort: true,
  fs: { deny: ['.env', '.env.*', '*.{crt,pem}', '**/.git/**', '**/.local/**', '**/backend/**', '**/.superpowers/**', '**/.codex/**'] },
 },
});
