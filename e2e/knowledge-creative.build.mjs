import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import react from '@vitejs/plugin-react';

const root = fileURLToPath(new URL('..', import.meta.url));
await build({
 configFile: false, envFile: false, publicDir: false,
 root: path.join(root, 'e2e/knowledge-creative-fixture'),
 cacheDir: path.join(root, '.local/knowledge-permission/vite-cache'),
 plugins: [react()], resolve: { alias: { '@': path.join(root, 'web') } },
 build: { outDir: path.resolve(process.env.ORAFO_KNOWLEDGE_DIST ?? path.join(root, '.local/knowledge-permission/dist')), emptyOutDir: true },
});
