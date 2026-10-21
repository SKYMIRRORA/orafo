#!/usr/bin/env node
// 重新抓取本目录保存的微信文章：正文、图片、视频元数据，并重建 article.md。
// 用法：node refetch.mjs [文章地址]
// 默认就是本目录 meta.json 里记的那一篇。图片会覆盖 images/ 下的同名文件。
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const metaPath = path.join(here, 'meta.json');
const defaultUrl = fs.existsSync(metaPath) ? JSON.parse(fs.readFileSync(metaPath, 'utf8')).sourceUrl : null;
const SRC = process.argv[2] || defaultUrl;
if (!SRC) throw new Error('没有文章地址：传一个 URL，或先有 meta.json。');

const UA =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36';
const referer = { Referer: SRC };

const decodeEntities = (s) =>
  s
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&nbsp;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/&#(\d+);/g, (_, d) => String.fromCodePoint(Number(d)))
    .replace(/&#x([0-9a-fA-F]+);/g, (_, h) => String.fromCodePoint(parseInt(h, 16)));
const stripTags = (s) => decodeEntities(s.replace(/<[^>]+>/g, '')).replace(/\s+/g, ' ').trim();
const guessExt = (u) => {
  const m = u.match(/wx_fmt=([a-zA-Z0-9]+)/);
  if (m) return m[1].toLowerCase() === 'jpeg' ? 'jpg' : m[1].toLowerCase();
  const e = u.match(/\.(png|jpe?g|gif|webp|bmp)/i);
  return e ? e[1].toLowerCase().replace('jpeg', 'jpg') : 'jpg';
};

// ---- 1. 原页 ----
const res = await fetch(SRC, {
  headers: { 'User-Agent': UA, 'Accept-Language': 'zh-CN,zh;q=0.9', Accept: 'text/html,*/*;q=0.8' },
});
if (!res.ok) throw new Error(`原页 HTTP ${res.status}`);
const html = Buffer.from(await res.arrayBuffer()).toString('utf8');
console.log('原页', html.length, '字符');

const pick = (re) => {
  const m = html.match(re);
  return m ? decodeEntities(m[1]) : null;
};
const title = stripTags(
  pick(/<h1[^>]*id="activity-name"[^>]*>([\s\S]*?)<\/h1>/i) ||
    pick(/<meta[^>]*property="og:title"[^>]*content="([^"]*)"/i) ||
    pick(/<title>([\s\S]*?)<\/title>/i) ||
    ''
);
const account = stripTags(pick(/<a[^>]*id="js_name"[^>]*>([\s\S]*?)<\/a>/i) || '');
const publishText = stripTags(pick(/<em[^>]*id="publish_time"[^>]*>([\s\S]*?)<\/em>/i) || '');
const ctM = html.match(/var\s+ct\s*=\s*["'](\d+)["']/);
const ct = ctM ? Number(ctM[1]) : null;

// ---- 2. 正文容器（按 div 深度配平）----
const startIdx = html.indexOf('id="js_content"');
if (startIdx < 0) throw new Error('没找到 js_content，页面可能要求登录或已改版。');
let contentHtml = '';
{
  const i = html.indexOf('>', startIdx) + 1;
  let depth = 1;
  const tagRe = /<(\/?)div\b[^>]*>/gi;
  tagRe.lastIndex = i;
  let m;
  while ((m = tagRe.exec(html))) {
    depth += m[1] === '/' ? -1 : 1;
    if (depth === 0) {
      contentHtml = html.slice(i, m.index);
      break;
    }
  }
}
fs.writeFileSync(path.join(here, 'content.html'), contentHtml, 'utf8');

// ---- 3. 图片与视频，按出现顺序 ----
const assets = [];
const tokenRe = /<img\b[^>]*>|<iframe\b[^>]*>/gi;
let tm;
while ((tm = tokenRe.exec(contentHtml))) {
  const tag = tm[0];
  if (/^<img/i.test(tag)) {
    const src =
      (tag.match(/data-src="([^"]+)"/i) || [])[1] ||
      (tag.match(/data-backsrc="([^"]+)"/i) || [])[1] ||
      (tag.match(/src="([^"]+)"/i) || [])[1] ||
      '';
    if (!src || src.startsWith('data:')) continue;
    const url = decodeEntities(src);
    if (assets.length && assets[assets.length - 1].url === url) continue;
    assets.push({ kind: 'image', url });
  } else {
    const vid = (tag.match(/data-mpvid="([^"]+)"/i) || [])[1];
    if (!vid) continue;
    const coverRaw = (tag.match(/data-cover="([^"]+)"/i) || [])[1] || '';
    const cover = coverRaw ? decodeURIComponent(coverRaw.split('\\x22')[0]) : '';
    assets.push({ kind: 'video', vid, cover });
  }
}
assets.forEach((a, i) => {
  a.index = i + 1;
  if (a.kind === 'image') a.file = `images/${String(a.index).padStart(2, '0')}.${guessExt(a.url)}`;
  else if (a.cover) a.coverFile = `images/cover-${String(a.index).padStart(2, '0')}.${guessExt(a.cover)}`;
});

// ---- 4. 下载 ----
fs.mkdirSync(path.join(here, 'images'), { recursive: true });
const ids = assets.filter((a) => a.kind === 'video').map((a) => a.vid);
const biz = pick(/var\s+biz\s*=\s*"([^"]+)"/) || '';
const mid = (html.match(/var\s+mid\s*=\s*"(\d+)"/) || [])[1] || '';
const idx = (html.match(/var\s+idx\s*=\s*"(\d+)"/) || [])[1] || '1';

const videoMeta = {};
for (const vid of ids) {
  const u = `https://mp.weixin.qq.com/mp/videoplayer?action=get_mp_video_play_url&preview=0&__biz=${encodeURIComponent(
    biz
  )}&mid=${mid}&idx=${idx}&vid=${vid}`;
  try {
    const r = await fetch(u, { headers: { 'User-Agent': UA, ...referer } });
    const j = await r.json();
    videoMeta[vid] = { vid, title: j.video_title ?? null, md5: j.video_md5 ?? null, vidsn: j.vidsn ?? null };
  } catch (e) {
    videoMeta[vid] = { vid, error: String(e.message) };
  }
}

const report = [];
for (const a of assets) {
  const job =
    a.kind === 'image'
      ? { url: a.url, file: a.file }
      : a.cover
        ? { url: a.cover, file: a.coverFile }
        : null;
  if (!job) continue;
  try {
    const r = await fetch(job.url, { headers: { 'User-Agent': UA, ...referer } });
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    const buf = Buffer.from(await r.arrayBuffer());
    fs.writeFileSync(path.join(here, job.file), buf);
    report.push({ index: a.index, kind: a.kind, file: job.file, bytes: buf.length });
  } catch (e) {
    report.push({ index: a.index, kind: a.kind, file: job.file, error: String(e.message) });
  }
}

// ---- 5. article.md ----
let work = contentHtml;
const tokens = [];
work = work.replace(/<img\b[^>]*>/gi, () => `\n\u0001${tokens.push('image') - 1}\u0001\n`);
work = work.replace(/<iframe\b[^>]*>/gi, () => `\n\u0001${tokens.push('video') - 1}\u0001\n`);
work = work.replace(/<br\s*\/?>/gi, '\n');
work = work.replace(/<\/(p|section|div|h1|h2|h3|h4|h5|li|blockquote|tr|figcaption)>/gi, '\n');
work = work.replace(/<h([1-6])\b[^>]*>/gi, (_, lv) => '\n' + '#'.repeat(Number(lv)) + ' ');
work = work.replace(/<li\b[^>]*>/gi, '- ');
work = work.replace(/<[^>]+>/g, '');
work = decodeEntities(work);

const lines = work
  .replace(/\u00a0/g, ' ')
  .replace(/\r/g, '')
  .split('\n')
  .map((l) => l.replace(/[ \t]+/g, ' ').trim())
  .filter((l) => l.length && l !== '-' && l !== '·' && l !== '•');

let cursor = 0;
const out = [];
for (const line of lines) {
  const m = line.match(/^\u0001(\d+)\u0001$/);
  if (m) {
    const a = assets[cursor++];
    if (!a) continue;
    if (a.kind === 'image') out.push(`![图 ${a.index}](${a.file})`);
    else {
      const t = videoMeta[a.vid]?.title;
      out.push(`> 视频 ${a.index}${t ? `《${t}》` : ''}　vid=${a.vid}　封面：${a.coverFile ?? '无'}`);
    }
    continue;
  }
  const h = line.match(/^([一二三四五六七八九十]+、.+)$/);
  out.push(h ? `## ${h[1]}` : line);
}
const body = out.join('\n\n').replace(/\n{3,}/g, '\n\n');

const meta = {
  title,
  account,
  publishTime: publishText || (ct ? new Date(ct * 1000).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' }) : null),
  publishTimestamp: ct,
  sourceUrl: SRC,
  imageCount: assets.filter((a) => a.kind === 'image').length,
  videoCount: assets.filter((a) => a.kind === 'video').length,
  fetchedAt: new Date().toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' }),
};
fs.writeFileSync(path.join(here, 'meta.json'), JSON.stringify(meta, null, 2), 'utf8');
fs.writeFileSync(path.join(here, 'images.json'), JSON.stringify(assets, null, 2), 'utf8');
fs.writeFileSync(path.join(here, 'videos.json'), JSON.stringify(Object.values(videoMeta), null, 2), 'utf8');
fs.writeFileSync(path.join(here, 'download-report.json'), JSON.stringify(report, null, 2), 'utf8');
fs.writeFileSync(
  path.join(here, 'article.md'),
  [
    `# ${title}`,
    '',
    `- 公众号：${account}`,
    `- 发布时间：${meta.publishTime ?? '未知'}`,
    `- 原文：${SRC}`,
    `- 抓取时间：${meta.fetchedAt}`,
    '',
    '---',
    '',
    body,
    '',
  ].join('\n'),
  'utf8'
);

const ok = report.filter((r) => r.bytes);
console.log(`图片/封面 ${ok.length}/${report.length} 成功，${meta.imageCount} 张正文图，${meta.videoCount} 段视频`);
for (const r of report.filter((x) => x.error)) console.log('失败', r.index, r.file, r.error);
console.log('已重建 article.md。article.html 需要另外重渲染（见 index.md）。');
