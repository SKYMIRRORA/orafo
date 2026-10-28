import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import react from '@vitejs/plugin-react';

const root = fileURLToPath(new URL('..', import.meta.url));
await build({
  configFile: false,
  envDir: false,
  // The live Vite app runs React StrictMode with development effects. Retain
  // that lifecycle here so a disposed draft client cannot hide behind a
  // production-only component fixture.
  define: { 'process.env.NODE_ENV': JSON.stringify('development') },
  root,
  publicDir: path.join(root, 'web/public'),
  plugins: [react()],
  resolve: { alias: { '@': path.join(root, 'web') } },
  build: {
    outDir: path.join(root, '.local/script-setter-v2/ui/build'),
    emptyOutDir: true,
    rollupOptions: { input: path.join(root, 'e2e/script-setter.html') },
  },
});
