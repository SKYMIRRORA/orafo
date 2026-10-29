import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';

const directory = path.dirname(fileURLToPath(import.meta.url)), root = path.dirname(directory);
const fixtureState = path.join(directory, 'model-search-recovery.fixture-state.ts');
const server = await createServer({
  configFile: false, envFile: false, root: directory, publicDir: false,
  resolve: { alias: { '@': path.join(root, 'web') } }, esbuild: { jsx: 'automatic' },
  plugins: [{
    name: 'isolated-model-management-component', enforce: 'pre',
    resolveId(source, importer) {
      const owner = importer?.replaceAll('\\', '/'), target = source.replaceAll('\\', '/');
      if (owner?.endsWith('/web/components/model-management.tsx') && (source === './auth-gate' || source === '@/lib/orafo/http' || target.endsWith('/web/lib/orafo/http'))) return fixtureState;
    },
    configureServer(server) {
      server.middlewares.use((request, response, next) => {
        if (new URL(request.url ?? '/', 'http://127.0.0.1:5537').pathname !== '/') return next();
        response.setHeader('Content-Type', 'text/html; charset=utf-8');
        response.end('<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8"><title>模型管理局部回归</title></head><body><div id="root"></div><script type="module" src="/model-search-recovery.fixture.tsx"></script></body></html>');
      });
    },
  }],
  server: {
    host: '127.0.0.1', port: 5537, strictPort: true,
    fs: { allow: [root], deny: ['.env', '.env.*', '*.{crt,pem}', '**/.git/**', '**/.local/**', '**/backend/**'] },
    proxy: { '/api': { target: 'http://127.0.0.1:1' }, '/__orafo': { target: 'http://127.0.0.1:1' } },
  },
});
await server.listen();
