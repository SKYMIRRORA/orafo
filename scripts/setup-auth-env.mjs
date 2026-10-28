import { appendFileSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { appendContactAuthConfig } from './lib/contact-auth-config.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const target = path.join(root, 'backend', '.env.local');
try {
  const existing = readFileSync(target, 'utf8');
  const template = readFileSync(path.join(root, 'backend', 'auth-login.env.example'), 'utf8');
  const result = appendContactAuthConfig(existing, template);
  if (result.added.length) {
    // An external edit during preparation must not be overwritten.
    if (readFileSync(target, 'utf8') !== existing) throw new Error('配置已在其他位置修改，请重新运行。');
    appendFileSync(target, result.content.slice(existing.length), { encoding: 'utf8', flag: 'a' });
    console.log(`已补入 ${result.added.length} 个空的登录配置项，原配置和值保持。请私下填写 backend/.env.local。`);
  } else console.log('登录配置项已存在，文件未改动。');
  console.log('邮箱与手机登录仍默认关闭。固定运行版本须由原维护窗口更新配置；本命令不启停服务。');
} catch (error) {
  console.error(error.code === 'ENOENT' ? '缺少本机配置或示例，请先按部署文档准备 backend/.env.local；未创建或覆盖文件。' : '登录配置未写入，请检查文件访问与并发修改后重试。');
  process.exitCode = 1;
}
