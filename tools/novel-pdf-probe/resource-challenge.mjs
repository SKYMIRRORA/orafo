// Immutable, test-only programs. This is not an API or a user-code endpoint.
import fs from 'node:fs/promises';
import net from 'node:net';
import { createHash } from 'node:crypto';
const mode = process.argv[2];
if (mode === 'engine-smoke') {
  const data = new Uint8Array(await fs.readFile('/input/document.pdf'));
  // Diagnostic text is exposed only for this exact self-generated synthetic
  // fixture, never for an uploaded/user PDF or arbitrary error body.
  if (createHash('sha256').update(data).digest('hex') !== '05c0a1174366b281cab634282148da076d8fa2305ceec458c2d841a326606a11') throw Error('not the fixed smoke fixture');
  const pdfjs = await import('./node_modules/pdfjs-dist/legacy/build/pdf.mjs');
  const task = pdfjs.getDocument({ data, stopAtErrors: true, isEvalSupported: false, useSystemFonts: false, disableFontFace: true, useWasm: false, standardFontDataUrl: '/opt/orafo/node_modules/pdfjs-dist/standard_fonts/', verbosity: pdfjs.VerbosityLevel.INFOS });
  try { const doc = await task.promise; const page = await doc.getPage(1); await page.getOperatorList(); const content = await page.getTextContent(); process.stdout.write(JSON.stringify({ nodeVersion: process.version, pages: doc.numPages, strings: content.items.map(item => item.str) }) + '\n'); }
  catch (error) { process.stdout.write(JSON.stringify({ error: String(error), stack: error.stack }) + '\n'); process.exitCode = 4; }
  finally { await task.destroy(); }
}
if (mode === 'cpu') { process.stdout.write('cpu-start\n'); for (;;) Math.sqrt(Math.random()); }
if (mode === 'memory') { process.stdout.write('memory-start\n'); const chunks = []; for (;;) chunks.push(Buffer.alloc(8 << 20, 0xff)); }
if (mode === 'cancel' || mode === 'wall') { process.stdout.write('waiting-start\n'); await new Promise(resolve => setTimeout(resolve, 60000)); }
if (mode === 'isolation') {
  const deniedWrite = async filename => { try { await fs.writeFile(filename, 'probe'); return false; } catch { return true; } };
  const missing = async filename => { try { await fs.stat(filename); return false; } catch { return true; } };
  const noTCP = address => new Promise(resolve => { const socket = net.connect({ host: address, port: 80 }); socket.setTimeout(150); socket.on('error', () => resolve(true)); socket.on('connect', () => { socket.destroy(); resolve(false); }); socket.on('timeout', () => { socket.destroy(); resolve(true); }); });
  const status = await fs.readFile('/proc/self/status', 'utf8');
  const facts = { uid65532: process.getuid() === 65532, noCaps: status.includes('CapEff:\t0000000000000000'), rootRO: await deniedWrite('/opt/orafo/forbidden'), inputRO: await deniedWrite('/input/document.pdf'), noShell: await missing('/bin/sh'), noHome: await missing('/root/.ssh'), noSocket: await missing('/var/run/docker.sock'), noWindows: await missing('/mnt/c/Users'), noSecrets: !process.env.DATABASE_URL && !process.env.ORAFO_SANDBOX_TOKEN, networkDenied: await noTCP('1.1.1.1'), metadataDenied: await noTCP('169.254.169.254') };
  process.stdout.write(JSON.stringify(facts) + '\n'); if (Object.values(facts).some(value => value !== true)) process.exitCode = 3;
}
