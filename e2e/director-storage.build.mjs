import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import react from '@vitejs/plugin-react';
const root = fileURLToPath(new URL('..', import.meta.url));
const outDir = path.resolve(process.env.ORAFO_DIRECTOR_STORAGE_DIST ?? path.join(root, '.local/director-storage/build'));
const relative = path.relative(path.join(root, '.local'), outDir);
if (!relative || relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) throw new Error('Director fixture output must be inside this checkout .local');
await build({ configFile: false, envDir: false, root, plugins: [react()], resolve: { alias: { '@': path.join(root, 'web') } }, css: { postcss: path.join(root, 'web') }, define: { 'import.meta.env.VITE_ORAFO_DEV_AUTO_LOGIN': JSON.stringify('false') }, build: { outDir, emptyOutDir: true, rollupOptions: { input: path.join(root, 'e2e/director-storage.html') } } });
