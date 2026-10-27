import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import react from '@vitejs/plugin-react';

const root = fileURLToPath(new URL('..', import.meta.url));

await build({
 configFile: false,
 envDir: false,
 root,
 plugins: [react()],
 resolve: { alias: { '@': path.join(root, 'web') } },
 build: {
  outDir: path.join(root, '.local/assistant-compose/build'),
  emptyOutDir: true,
  rollupOptions: { input: path.join(root, 'e2e/assistant-compose.html') },
 },
});
