import { Agent } from "node:http";
import { createRequire } from "node:module";
import path from "node:path";
import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";
import { searchForWorkspaceRoot } from "vite";
import { createDevSessionMiddleware } from '../scripts/lib/dev-session.mjs';
import { observeFrom } from '../packages/cli/src/identity.mjs';

const root = path.dirname(fileURLToPath(import.meta.url));
// A managed checkout may itself live below the user's .codex directory. Deny
// repository-local Codex files without denying every source in that checkout.
const repositoryCodexFiles = `${path.dirname(root).replace(/\\/g, '/')}/**/.codex/**`;
// Dependencies can be shared through a junction. Help fonts must be readable
// from that package's physical directory without exposing the other checkout.
const helpFontRoot = path.dirname(createRequire(import.meta.url).resolve('@fontsource-variable/noto-sans-sc/package.json'));
// Keep the browser Origin so the Go API's allow-list check sees the dev server; reuse connections so bursts of
// requests do not exhaust local ports on Windows.
const apiTarget = process.env.ORAFO_API_TARGET ?? "http://127.0.0.1:8790";
const release = observeFrom(root);
const apiAgent = new Agent({ keepAlive: true, maxSockets: 64 });
const apiProxy = {
  "/api/v1": { target: apiTarget, changeOrigin: false, agent: apiAgent },
  "/health": { target: apiTarget, changeOrigin: false, agent: apiAgent },
};

export default defineConfig(({ command, mode }) => {
 const autoLogin = command === 'serve' && mode !== 'test' && process.env.ORAFO_DEV_AUTO_LOGIN !== 'false' && !(process.env.ORAFO_API_TARGET ?? '').includes(':8791');
 return {
  root,
  appType: "spa",
  plugins: [react(), { name: 'orafo-local-dev-session', apply: 'serve', configureServer(server) { server.middlewares.use(createDevSessionMiddleware({ enabled: autoLogin, apiTarget: process.env.ORAFO_API_TARGET ?? 'http://127.0.0.1:8790', credentialPath: path.resolve(root, '../.local/deployment-login.json') })); } }],
  define: {
   'import.meta.env.VITE_ORAFO_DEV_AUTO_LOGIN': JSON.stringify(autoLogin ? 'true' : 'false'),
   __ORAFO_RELEASE__: JSON.stringify(release.release),
   __ORAFO_COMMIT__: JSON.stringify(release.commit),
   __ORAFO_DIRTY__: JSON.stringify(release.dirty),
   __ORAFO_DISPLAY__: JSON.stringify(release.display),
  },
  resolve: { alias: { "@": root } },
  server: { ...(process.env.ORAFO_DEV_HOST ? { host: process.env.ORAFO_DEV_HOST } : {}), port: 5173, proxy: apiProxy, fs: { allow: [searchForWorkspaceRoot(root), helpFontRoot], deny: ['.env', '.env.*', '*.{crt,pem}', '**/.git/**', '**/.local/**', '**/backend/**', '**/.superpowers/**', repositoryCodexFiles] } },
  preview: { proxy: apiProxy },
  test: { environment: "node", include: ["lib/**/*.test.ts", "components/local-production-workbench.test.tsx"] },
 };
});
