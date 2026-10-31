import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { build } from 'vite';
import react from '@vitejs/plugin-react';
const root = fileURLToPath(new URL('..', import.meta.url));
const sources = ['web/lib/orafo/creative-shell-resident-nav.ts', 'web/components/studio-sidebar.tsx', 'web/components/studio-sidebar-support.css', 'web/components/studio-secondary-nav.tsx', 'web/components/studio-secondary-nav.css', 'web/lib/orafo/studio-navigation.ts', 'web/components/ui/sidebar.tsx', 'web/components/ui/dropdown-menu.tsx', 'web/components/studio-shell-mode-switch.tsx', 'web/components/canvas/canvas-chrome.tsx', 'web/app/globals.css', 'e2e/sidebar-4nav.fixture.tsx', 'e2e/sidebar-4nav.html'];
const fingerprint = async () => Promise.all(sources.map(async source => ({ path: source, sha256: createHash('sha256').update(await readFile(path.join(root, source))).digest('hex') })));
const before = await fingerprint();
await build({ configFile: false, envDir: false, root, plugins: [react()], resolve: { alias: { '@': path.join(root, 'web') } },
  css: { postcss: path.join(root, 'web') }, define: { 'import.meta.env.VITE_ORAFO_DEV_AUTO_LOGIN': JSON.stringify('false') },
  build: { outDir: path.join(root, '.local/web5-sidebar-reconcile/build'), emptyOutDir: true, rollupOptions: { input: path.join(root, 'e2e/sidebar-4nav.html') } } });
const after = await fingerprint();
if (JSON.stringify(before) !== JSON.stringify(after)) throw new Error('Navigation source changed during fixture build; rebuild before testing.');
await writeFile(path.join(root, '.local/web5-sidebar-reconcile/build-receipt.json'), JSON.stringify({ builtAt: new Date().toISOString(), scope: 'production navigation components with synthetic callbacks, no App/auth/API', sources: after }, null, 2) + '\n');
