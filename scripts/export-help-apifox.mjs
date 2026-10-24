import { createHash } from 'node:crypto';
import { mkdir, readFile, readdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveHelpUrl } from '../web/lib/orafo/help-url.mjs';

export const projectRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const sha256 = value => createHash('sha256').update(value).digest('hex');
const nonempty = value => typeof value === 'string' && value.trim().length > 0;

export function validatePublicUrl(value) {
  if (value === '') return;
  if (!resolveHelpUrl(value)) throw new Error('Apifox 地址必须是不含空白、账号密码或登录参数的公开 HTTPS 地址。');
}

export async function validateHelpProject(rootDir = projectRoot) {
  const helpDir = path.join(rootDir, 'docs', 'help');
  const catalog = JSON.parse(await readFile(path.join(helpDir, 'catalog.json'), 'utf8'));
  const config = JSON.parse(await readFile(path.join(helpDir, 'apifox.json'), 'utf8'));
  const actions = JSON.parse(await readFile(path.join(helpDir, 'actions.json'), 'utf8'));
  if (!Array.isArray(catalog) || !catalog.length) throw new Error('帮助目录不能为空。');
  const ids = new Set();
  const files = new Set();
  for (const article of catalog) {
    if (!article || typeof article !== 'object' || !/^[a-z][a-z0-9-]*$/.test(article.id ?? '') || ids.has(article.id)) throw new Error('帮助目录包含无效或重复 ID。');
    ids.add(article.id);
    if (![article.title, article.category, article.summary].every(nonempty)) throw new Error(`帮助条目缺少标题、分类或摘要：${article.id}`);
    if (!Array.isArray(article.keywords) || !article.keywords.length || !article.keywords.every(nonempty)) throw new Error(`帮助条目缺少有效关键词：${article.id}`);
    if (article.file !== `articles/${article.id}.md` || files.has(article.file)) throw new Error(`帮助正文必须使用对应 ID 的独立 Markdown 文件：${article.id}`);
    files.add(article.file);
    if (!Array.isArray(article.related) || new Set(article.related).size !== article.related.length || article.related.includes(article.id)) throw new Error(`相关帮助重复或指向自身：${article.id}`);
  }
  const articles = [];
  for (const article of catalog) {
    if (article.related.some(id => !ids.has(id))) throw new Error(`相关帮助不存在：${article.id}`);
    const body = await readFile(path.join(helpDir, article.file), 'utf8');
    for (const match of body.matchAll(/\]\((#orafo-open\/[^)]*)\)/g)) {
      const id = match[1].slice('#orafo-open/'.length);
      if (!Object.prototype.hasOwnProperty.call(actions, id)) throw new Error(`帮助入口未登记：${article.id} → ${id}`);
    }
    if (!body.startsWith(`# ${article.title}\n`) && !body.startsWith(`# ${article.title}\r\n`)) throw new Error(`正文标题与目录不一致：${article.id}`);
    if (!/^## .+/m.test(body)) throw new Error(`帮助正文缺少操作小节：${article.id}`);
    articles.push({ ...article, body });
  }
  const articleFiles = await readdir(path.join(helpDir, 'articles'));
  if (articleFiles.some(file => file.endsWith('.md') && !files.has(`articles/${file}`))) throw new Error('存在未登记的帮助正文，请先更新目录。');
  if (!config || typeof config !== 'object' || typeof config.siteUrl !== 'string' || !config.articles || Array.isArray(config.articles) || typeof config.articles !== 'object') throw new Error('Apifox 配置须包含 siteUrl 和 articles。');
  validatePublicUrl(config.siteUrl);
  for (const [id, value] of Object.entries(config.articles)) {
    if (!ids.has(id)) throw new Error(`Apifox 映射指向不存在的帮助：${id}`);
    validatePublicUrl(value);
  }
  return { articles, config };
}

export async function exportHelp({ rootDir = projectRoot, outDir = path.join(rootDir, '.local', 'apifox-help'), includeInternalApi = false } = {}) {
  const { articles, config } = await validateHelpProject(rootDir);
  const output = path.resolve(outDir);
  const relativeOutput = path.relative(path.resolve(rootDir), output);
  const outsideRepository = relativeOutput.startsWith(`..${path.sep}`) || path.isAbsolute(relativeOutput);
  const insideLocal = relativeOutput.startsWith(`.local${path.sep}`);
  if (!outsideRepository && !insideLocal) throw new Error('导出目录不能覆盖源码；请使用 .local 内的子目录或仓库外目录。');
  let internalApi;
  if (includeInternalApi) {
    internalApi = await readFile(path.join(rootDir, 'backend', 'openapi.json'));
    const spec = JSON.parse(internalApi.toString('utf8'));
    if (!spec.openapi || !spec.paths) throw new Error('内部 API 文件不是有效 OpenAPI 文档。');
  }
  // Never delete an existing output folder. Refuse stale articles so a bulk
  // import cannot accidentally include a document removed from the catalog.
  const expected = new Set(articles.map(article => path.basename(article.file)));
  try {
    const existing = await readdir(path.join(output, 'articles'));
    if (existing.some(file => file.endsWith('.md') && !expected.has(file))) throw new Error('导出目录含旧文章，请使用新的空目录后再导出。');
  } catch (error) { if (error.code !== 'ENOENT') throw error; }
  await mkdir(path.join(output, 'articles'), { recursive: true });
  const entries = [];
  for (const article of articles) {
    await writeFile(path.join(output, article.file), article.body, 'utf8');
    const { body, ...metadata } = article;
    entries.push({ ...metadata, sha256: sha256(body) });
  }
  const manifest = {
    schemaVersion: 1,
    purpose: '仅导入 articles/ 内的普通帮助 Markdown；本文件不是 Apifox 项目备份格式。',
    source: 'docs/help/catalog.json',
    apifox: config,
    articles: entries,
    ...(includeInternalApi ? { internalApi: { file: 'internal-api/openapi.json', sha256: sha256(internalApi), visibility: 'internal', publishWithCreatorHelp: false } } : {}),
  };
  if (internalApi) {
    await mkdir(path.join(output, 'internal-api'), { recursive: true });
    await writeFile(path.join(output, 'internal-api', 'openapi.json'), internalApi);
    await writeFile(path.join(output, 'internal-api', 'README.md'), '# 内部开发文档\n\n此规范含开发接口。仅导入内部项目或内部目录，导入后核对可见性；不要加入普通帮助站的发布范围。\n', 'utf8');
  }
  await writeFile(path.join(output, 'manifest.json'), `${JSON.stringify(manifest, null, 2)}\n`, 'utf8');
  await writeFile(path.join(output, 'README.md'), '# Apifox 帮助导入包\n\n在 Apifox 项目中批量导入 articles/ 内的 Markdown，每个文件对应一篇帮助。manifest.json 用于核对 ID、来源文件和摘要，不是 Apifox 导入格式。\n\n发布前预览并检查可见范围。取得真实文档站地址和逐篇链接后，更新仓库 docs/help/apifox.json 并重新构建前端。完整维护步骤见仓库 docs/help/README.md。\n\ninternal-api/（若存在）只供内部研发使用，不能一起发布到普通帮助站。\n', 'utf8');
  return { outDir: output, manifest };
}

async function main() {
  const args = process.argv.slice(2);
  const allowed = new Set(['--check', '--include-internal-api', '--out-dir']);
  let outDir;
  for (let index = 0; index < args.length; index += 1) {
    if (!allowed.has(args[index])) throw new Error(`未知参数：${args[index]}`);
    if (args[index] === '--out-dir') {
      outDir = args[++index];
      if (!outDir || outDir.startsWith('--')) throw new Error('--out-dir 后需要目录路径。');
    }
  }
  if (args.includes('--check')) {
    const { articles } = await validateHelpProject();
    process.stdout.write(`帮助目录、${articles.length} 篇正文、关联与 Apifox 地址配置检查通过。\n`);
    return;
  }
  const result = await exportHelp({ ...(outDir ? { outDir } : {}), includeInternalApi: args.includes('--include-internal-api') });
  process.stdout.write(`已导出 ${result.manifest.articles.length} 篇帮助到 ${result.outDir}\n`);
  process.stdout.write(args.includes('--include-internal-api') ? '内部 OpenAPI 已单独保存；不要加入普通帮助站发布范围。\n' : '未导出内部 API，也未连接或上传到 Apifox。\n');
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch(error => { process.stderr.write(`帮助导出失败：${error.message}\n`); process.exitCode = 1; });
}
