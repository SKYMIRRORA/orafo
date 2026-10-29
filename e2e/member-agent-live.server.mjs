import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { preview } from 'vite';

if (!process.env.ORAFO_MEMBER_AGENT_DIST || !process.env.ORAFO_MEMBER_AGENT_FIXTURE_DIR) throw Error('Explicit frozen build and owned member fixture required.');
const root = fileURLToPath(new URL('..', import.meta.url));
const outDir = path.resolve(process.env.ORAFO_MEMBER_AGENT_DIST);
await fs.access(path.join(outDir, 'index.html'));
const fixture = JSON.parse(await fs.readFile(path.join(process.env.ORAFO_MEMBER_AGENT_FIXTURE_DIR, 'fixture.json'), 'utf8'));
if (fixture.api !== 'http://127.0.0.1:18791' || fixture.isolatedSchema !== true) throw Error('Only the owned loopback member API is supported.');
await preview({ configFile: false, envFile: false, root: path.join(root, 'web'), publicDir: false, appType: 'spa', build: { outDir }, preview: { host: '127.0.0.1', port: 5421, strictPort: true, proxy: { '/api': { target: fixture.api }, '/__orafo': { target: 'http://127.0.0.1:1' } } } });
