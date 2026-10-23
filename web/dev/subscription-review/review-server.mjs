import http from 'node:http';
import { createReadStream } from 'node:fs';
import { readFile, realpath, stat } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { readResponses } from './billing-fixture.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const designs = new Set(['original', 'a', 'b', 'c', 'final']);
const variantNames = new Set(['a.css', 'b.css', 'c.css']);
const shotNames = new Set([...designs].flatMap(design => ['desktop', 'mobile', 'desktop-full', 'mobile-full', 'bottom-desktop', 'bottom-mobile', 'comparison-desktop', 'comparison-mobile', 'annual-desktop', 'annual-mobile', 'annual-320', 'annual-1180', 'selected-desktop', 'selected-mobile', 'short-confirm', 'keyboard-desktop'].map(view => `${design}-${view}.png`)));
const contentTypes = { '.html': 'text/html; charset=utf-8', '.js': 'application/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.json': 'application/json; charset=utf-8', '.svg': 'image/svg+xml', '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp', '.gif': 'image/gif', '.ico': 'image/x-icon', '.woff2': 'font/woff2', '.woff': 'font/woff', '.ttf': 'font/ttf' };

function options(argv) {
  const result = {};
  for (let index = 0; index < argv.length; index += 2) {
    const name = argv[index];
    if (!['--base-dist', '--final-dist', '--shots'].includes(name) || !argv[index + 1]) throw new Error('Usage: node review-server.mjs --base-dist <directory> --final-dist <directory> --shots <directory>');
    result[name.slice(2)] = path.resolve(argv[index + 1]);
  }
  if (!result['base-dist'] || !result['final-dist'] || !result.shots) throw new Error('Supply --base-dist, --final-dist, and --shots.');
  return result;
}

const inside = (root, file) => {
  const relative = path.relative(root, file);
  return relative !== '' && relative !== '..' && !relative.startsWith(`..${path.sep}`) && !path.isAbsolute(relative);
};
async function directory(input) {
  const resolved = await realpath(input).catch(() => null);
  return resolved && (await stat(resolved)).isDirectory() ? resolved : null;
}
async function safeFile(rootInput, relative) {
  const root = await directory(rootInput);
  if (!root) return null;
  const candidate = path.resolve(root, relative);
  if (!inside(root, candidate)) return null;
  const file = await realpath(candidate).catch(() => null);
  return file && inside(root, file) && (await stat(file)).isFile() ? file : null;
}
function json(res, status, value) {
  res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' });
  res.end(JSON.stringify(value));
}
async function sendFile(req, res, file) {
  const type = contentTypes[path.extname(file).toLowerCase()];
  if (!type) return json(res, 404, { message: 'Not found' });
  const info = await stat(file);
  res.writeHead(200, { 'Content-Type': type, 'Content-Length': info.size, 'Cache-Control': 'no-store' });
  if (req.method === 'HEAD') return res.end();
  createReadStream(file).on('error', () => res.destroy()).pipe(res);
}

function driver(query) {
  const settings = JSON.stringify(query).replaceAll('<', '\\u003c');
  return `<script>(()=>{const settings=${settings};document.documentElement.dataset.reviewDesign=settings.design;let opened=false,finished=false;const deadline=Date.now()+20000;const timer=setInterval(()=>{if(Date.now()>deadline){clearInterval(timer);document.documentElement.dataset.reviewError='membership-not-ready';return;}if(!opened&&document.querySelector('.billing-entry')){opened=true;window.dispatchEvent(new Event('orafo:open-membership'));}const plans=document.querySelectorAll('.membership-plan');if(plans.length!==5||finished)return;const cycle=document.querySelector('.billing-cycle button[aria-pressed="'+(settings.cycle==='year'?'false':'true')+'"]');if(settings.cycle==='year'){const year=[...document.querySelectorAll('.billing-cycle button')].find(button=>button.textContent.includes('年付'));if(year?.getAttribute('aria-pressed')!=='true'){year?.click();return;}}if(settings.selected){const plan=document.querySelector('.membership-plan[data-tier="'+settings.selected+'"]');if(plan?.getAttribute('data-selected')!=='true'){plan?.querySelector('.plan-cta')?.click();return;}}finished=true;clearInterval(timer);document.querySelector('.billing-scroll')?.scrollTo(0,0);requestAnimationFrame(()=>requestAnimationFrame(()=>{document.documentElement.dataset.reviewReady='true';window.parent?.postMessage({type:'subscription-review-ready',...settings},location.origin);}));},40);})();</script>`;
}

export function createReviewServer(config) {
  const state = { reads: 0, blockedWrites: 0, unknownReads: [] };
  return http.createServer(async (req, res) => {
    res.setHeader('X-Content-Type-Options', 'nosniff');
    res.setHeader('Referrer-Policy', 'no-referrer');
    res.setHeader('Content-Security-Policy', "default-src 'self' data: blob:; connect-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; font-src 'self' data:; frame-src 'self'");
    try {
      const url = new URL(req.url, 'http://127.0.0.1:5327');
      const pathname = decodeURIComponent(url.pathname);
      if (!['GET', 'HEAD'].includes(req.method)) {
        state.blockedWrites++;
        return json(res, 405, { code: 'review_read_only', message: '设计预览只读，不创建订单或修改数据。' });
      }
      if (pathname.includes('\\') || pathname.includes('\0') || pathname.split('/').some(part => part.startsWith('.'))) return json(res, 403, { message: 'Forbidden' });
      if (pathname === '/__review/health') return json(res, 200, { review: 'subscription-designs', readOnly: true, baseReady: !!await safeFile(config['base-dist'], 'index.html'), finalReady: !!await safeFile(config['final-dist'], 'index.html'), ...state });
      if (pathname === '/') return sendFile(req, res, path.join(here, 'index.html'));
      if (pathname === '/__app') {
        const design = url.searchParams.get('design') ?? 'original';
        if (!designs.has(design)) return json(res, 400, { message: 'Unknown design' });
        const index = await safeFile(config[design === 'final' ? 'final-dist' : 'base-dist'], 'index.html');
        if (!index) return json(res, 503, { message: '设计构建还在准备，请稍后刷新。' });
        const cycle = url.searchParams.get('cycle') === 'year' ? 'year' : 'month';
        const selected = ['chenghuai', 'yishi', 'yufeng', 'lingxu', 'yuhua'].includes(url.searchParams.get('selected')) ? url.searchParams.get('selected') : '';
        const override = ['a', 'b', 'c'].includes(design) ? `<link rel="stylesheet" href="/__review/variants/${design}.css">` : '';
        const html = (await readFile(index, 'utf8')).replace('</head>', `${override}${driver({ design, cycle, selected })}</head>`);
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store' });
        return res.end(req.method === 'HEAD' ? '' : html);
      }
      if (pathname.startsWith('/__review/variants/')) {
        const name = pathname.slice('/__review/variants/'.length);
        const file = variantNames.has(name) ? await safeFile(path.join(here, 'variants'), name) : null;
        return file ? sendFile(req, res, file) : json(res, 404, { message: 'Not found' });
      }
      if (pathname.startsWith('/__review/screens/')) {
        const name = pathname.slice('/__review/screens/'.length);
        const file = shotNames.has(name) ? await safeFile(config.shots, name) : null;
        return file ? sendFile(req, res, file) : json(res, 404, { message: '截图还在准备' });
      }
      if (pathname.startsWith('/api/')) {
        state.reads++;
        if (readResponses.has(pathname)) return json(res, 200, readResponses.get(pathname));
        state.unknownReads.push(pathname);
        return json(res, 404, { code: 'review_unavailable', message: '此项未连接真实服务。' });
      }
      if (pathname === '/favicon.svg' || ['/assets/', '/fonts/', '/images/', '/model-icons/'].some(prefix => pathname.startsWith(prefix))) {
        const relative = pathname.slice(1);
        const file = await safeFile(config['final-dist'], relative) ?? await safeFile(config['base-dist'], relative);
        if (file) return sendFile(req, res, file);
      }
      return json(res, 404, { message: 'Not found' });
    } catch {
      if (!res.headersSent) json(res, 400, { message: 'Invalid request' });
      else res.destroy();
    }
  });
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const config = options(process.argv.slice(2));
  const server = createReviewServer(config);
  server.listen(5327, '127.0.0.1', () => console.log(JSON.stringify({ review: 'subscription-designs', pid: process.pid, url: 'http://127.0.0.1:5327', readOnly: true })));
  for (const signal of ['SIGTERM', 'SIGINT']) process.on(signal, () => server.close(() => process.exit(0)));
}
