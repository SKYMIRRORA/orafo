import { execFileSync } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { auditMarkdown } from './lib/documentation-links.mjs';

export async function checkDocumentation(root) {
  const files = [...new Set(execFileSync('git', ['ls-files', '--cached', '-z'], { cwd: root, encoding: 'utf8', maxBuffer: 20e6 }).split('\0').filter(Boolean))];
  const markdownFiles = files.filter(file => /\.md$/i.test(file)), documents = new Map();
  let cursor = 0;
  await Promise.all(Array.from({ length: Math.min(32, markdownFiles.length) }, async () => {
    while (cursor < markdownFiles.length) {
      const file = markdownFiles[cursor++];
      // Missing tracked Markdown fails rather than silently reducing coverage.
      documents.set(file, await readFile(path.join(root, file), 'utf8'));
    }
  }));
  const report = auditMarkdown(new Map([...documents].sort(([a], [b]) => a.localeCompare(b))), files);
  return { ...report, trackedFiles: files.length, inventory: 'git-index-only' };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  if (process.argv.slice(2).some(argument => argument !== '--json')) throw new Error('Usage: node scripts/check-docs.mjs [--json]');
  const root = fileURLToPath(new URL('../', import.meta.url));
  const report = await checkDocumentation(root);
  if (process.argv.includes('--json')) console.log(JSON.stringify(report, null, 2));
  else {
    for (const error of report.errors) console.error(`${error.file}:${error.line}: ${error.target} → ${error.resolved ?? error.reason}`);
    const historical = report.localEvidence.filter(item => item.boundary === 'historical-local-evidence').length;
    console.log(`Git index Markdown ${report.documents} 份，Git路径 ${report.trackedFiles} 个，Markdown目标 ${report.links} 条（含外链/片段），源码/文档断链 ${report.errors.length} 条。`);
    console.log(`本机证据 ${report.localEvidence.length - historical} 条、历史文档本机证据 ${historical} 条均未核；--json 可列完整引用。未检查锚点、原始HTML链接或外链；非完整CommonMark审计，不证明原件存在、业务完成或页面已部署。`);
  }
  if (report.errors.length) process.exitCode = 1;
}
