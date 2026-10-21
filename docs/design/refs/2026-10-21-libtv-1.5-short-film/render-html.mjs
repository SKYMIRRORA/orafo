#!/usr/bin/env node
// 把本目录的 article.md 渲染成可直接用浏览器打开的自包含 article.html。
// 用法：node render-html.mjs
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const md = fs.readFileSync(path.join(here, 'article.md'), 'utf8');
const meta = JSON.parse(fs.readFileSync(path.join(here, 'meta.json'), 'utf8'));
const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

const out = [];
for (const raw of md.split(/\n{2,}/)) {
  const b = raw.trim();
  if (!b) continue;
  if (b === '---') { out.push('<hr>'); continue; }
  if (b.startsWith('## ')) { out.push(`<h2>${esc(b.slice(3))}</h2>`); continue; }
  if (b.startsWith('# ')) { out.push(`<h1>${esc(b.slice(2))}</h1>`); continue; }
  if (b.startsWith('> ')) {
    out.push(`<div class="video">${b.split('\n').map((l) => esc(l.replace(/^>\s?/, ''))).join('<br>')}</div>`);
    continue;
  }
  const img = b.match(/^!\[([^\]]*)\]\(([^)]+)\)$/);
  if (img) {
    out.push(`<figure><img src="${img[2]}" alt="${esc(img[1])}"><figcaption>${esc(img[1])}</figcaption></figure>`);
    continue;
  }
  const lines = b.split('\n');
  if (lines.every((l) => l.startsWith('- '))) {
    out.push('<ul>' + lines.map((l) => `<li>${esc(l.slice(2))}</li>`).join('') + '</ul>');
    continue;
  }
  out.push(`<p>${lines.map(esc).join('<br>')}</p>`);
}

const html = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(meta.title)}</title>
<style>
  :root { color-scheme: light dark; }
  body { margin: 0; padding: 40px 20px 80px; background: #0d0f10; color: #e6e8e9;
         font-family: "Noto Sans SC", "PingFang SC", "Microsoft YaHei", system-ui, sans-serif;
         line-height: 1.85; }
  main { max-width: 760px; margin: 0 auto; }
  h1 { font-size: 26px; line-height: 1.45; margin: 0 0 24px; font-weight: 600; }
  h2 { font-size: 19px; margin: 44px 0 16px; padding-left: 12px; border-left: 3px solid #4ee0b5; font-weight: 600; }
  p { margin: 0 0 18px; font-size: 16px; font-weight: 400; }
  ul { margin: 0 0 20px; padding-left: 22px; color: #a8b0b4; font-size: 14px; }
  hr { border: 0; border-top: 1px solid #24282a; margin: 28px 0; }
  figure { margin: 22px 0 26px; }
  figure img { width: 100%; height: auto; border-radius: 8px; display: block; background: #16191b; }
  figcaption { font-size: 12px; color: #7c868b; margin-top: 8px; }
  .video { margin: 22px 0; padding: 14px 16px; background: #15191b; border: 1px solid #24282a;
           border-radius: 8px; font-size: 13px; color: #8fa0a6; word-break: break-all; }
  footer { margin-top: 56px; padding-top: 20px; border-top: 1px solid #24282a;
           font-size: 12px; color: #6e797e; }
  a { color: #4ee0b5; }
</style>
</head>
<body>
<main>
${out.join('\n')}
<footer>原文：<a href="${meta.sourceUrl}">${meta.sourceUrl}</a><br>
公众号「${esc(meta.account ?? '')}」，${esc(meta.publishTime ?? '')}　·　存档于 ${esc(meta.fetchedAt ?? '')}，共 ${meta.imageCount} 张图、${meta.videoCount} 段视频（视频只有标题和封面）</footer>
</main>
</body>
</html>
`;
fs.writeFileSync(path.join(here, 'article.html'), html, 'utf8');
console.log('已写 article.html', html.length, '字符');
