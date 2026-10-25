import path from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
// Offline visual review only. No API proxy, credentials or automatic login.
export default defineConfig({
 root, appType: 'mpa', plugins: [react()],
 cacheDir: path.join(root, '.local/canvas-icon-vite-cache'),
 resolve: { alias: { '@': path.join(root, 'web') } },
 css: { postcss: path.join(root, 'web') },
 server: { host: '127.0.0.1', port: 5212, strictPort: true, fs: { allow: [root], deny: ['.env', '.env.*', '*.{crt,pem}', '**/.git/**', '**/.local/**', '**/backend/**'] } },
});
