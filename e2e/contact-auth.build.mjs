import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import react from '@vitejs/plugin-react';
const root = fileURLToPath(new URL('..', import.meta.url));
await build({
  configFile: false, envDir: false, root, plugins: [react()],
  resolve: { alias: { '@': path.join(root, 'web') } },
  css: { postcss: path.join(root, 'web') },
  define: { 'import.meta.env.VITE_ORAFO_DEV_AUTO_LOGIN': JSON.stringify('false') },
  build: { outDir: path.join(root, '.local/contact-auth/build'), emptyOutDir: true, rollupOptions: { input: path.join(root, 'e2e/contact-auth.html') } },
});
