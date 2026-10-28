import { parseEnvFile } from './env-file.mjs';

// Preserve all existing bytes and values, including empty operator choices.
// The tracked template is deliberately inert: never install example credentials.
export function appendContactAuthConfig(existing, template) {
  const present = parseEnvFile(existing);
  const defaults = parseEnvFile(template);
  for (const [key, value] of Object.entries(defaults)) {
    if (!(key === 'ORAFO_DEVELOPER_USER_IDS' || key.startsWith('ORAFO_AUTH_')) || value !== '') {
      throw new Error('登录配置示例必须只包含空的登录配置项。');
    }
  }
  const added = Object.keys(defaults).filter(key => !Object.hasOwn(present, key));
  if (!added.length) return { content: existing, added };
  const eol = existing.includes('\r\n') ? '\r\n' : '\n';
  const prefix = existing && !existing.endsWith('\n') ? eol : '';
  const comments = template.split(/\r?\n/).filter(line => !line.trim() || line.trimStart().startsWith('#') || added.includes(line.split('=')[0].trim())).join(eol);
  return { content: existing + prefix + eol + comments.replace(/(?:\r?\n)*$/, '') + eol, added };
}

// The ordinary test profile must not inherit a real sender from shell or local env.
// Dedicated synthetic TLS tests construct their own per-test sender separately.
export function isolateContactAuthTestEnv(base) {
  const env = { ...base };
  for (const key of Object.keys(env)) if (key.startsWith('ORAFO_AUTH_')) env[key] = '';
  env.ORAFO_AUTH_OTP_SECRET = '';
  return env;
}
