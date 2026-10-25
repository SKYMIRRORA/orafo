import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { lstatSync, readFileSync, realpathSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const fields = ['version', 'entrypoint', 'entrypointSHA256', 'plan', 'planSHA256'];
const environmentKeys = new Set(['systemroot', 'windir', 'comspec', 'temp', 'tmp', 'userprofile', 'localappdata', 'appdata', 'programdata', 'programfiles', 'programfiles(x86)', 'commonprogramfiles', 'commonprogramfiles(x86)', 'homedrive', 'homepath', 'number_of_processors', 'processor_architecture', 'os', 'pathext', 'path']);
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');
const samePath = (left, right) => process.platform === 'win32' ? left.toLowerCase() === right.toLowerCase() : left === right;
const invalid = reason => new Error(`固定运行版本配置无效：${reason}。已停止启动，不会改用旧源码。`);

function ordinaryFile(file, label, maximumBytes) {
  if (typeof file !== 'string' || !path.isAbsolute(file) || file.includes('\0')) throw invalid(`${label}必须是绝对文件路径`);
  const resolved = path.resolve(file);
  const info = lstatSync(resolved);
  if (!info.isFile() || info.isSymbolicLink() || !samePath(realpathSync(resolved), resolved)) throw invalid(`${label}必须是本机普通文件`);
  if (info.size > maximumBytes) throw invalid(`${label}超过大小上限`);
  return { path: resolved, bytes: readFileSync(resolved) };
}

function validate(value) {
  if (!value || typeof value !== 'object' || Array.isArray(value) || Object.keys(value).length !== fields.length || Object.keys(value).some(key => !fields.includes(key))) throw invalid('只允许五个固定字段');
  if (value.version !== 1) throw invalid('不支持的版本');
  for (const key of ['entrypointSHA256', 'planSHA256']) if (typeof value[key] !== 'string' || !/^[a-f0-9]{64}$/i.test(value[key])) throw invalid(`${key}格式错误`);
  const entrypoint = ordinaryFile(value.entrypoint, '监督器', 1024 * 1024);
  const plan = ordinaryFile(value.plan, '已审计划', 16 * 1024 * 1024);
  if (path.basename(entrypoint.path) !== 'supervisor.mjs' || !/^control-plan-[a-zA-Z0-9._-]+\.json$/.test(path.basename(plan.path))) throw invalid('监督器或计划名称不符合固定入口');
  if (!samePath(path.dirname(entrypoint.path), path.dirname(plan.path))) throw invalid('监督器和已审计划必须位于同一目录');
  if (sha256(entrypoint.bytes) !== value.entrypointSHA256.toLowerCase()) throw invalid('监督器 SHA256 不一致');
  if (sha256(plan.bytes) !== value.planSHA256.toLowerCase()) throw invalid('已审计划 SHA256 不一致');
  return Object.freeze({ version: 1, entrypoint: entrypoint.path, entrypointSHA256: value.entrypointSHA256.toLowerCase(), plan: plan.path, planSHA256: value.planSHA256.toLowerCase(), directory: path.dirname(entrypoint.path) });
}

/** A missing local controller keeps the original dev entry point available. */
export function readDevRuntimeController({ root, profile = 'dev' }) {
  // --no-web only suppresses the frontend. It must not bypass the fixed
  // controller and fall through to rebuilding old API/worker sources.
  if (profile !== 'dev') return null;
  const configPath = path.resolve(root, '.local/dev-runtime-controller.json');
  try { lstatSync(configPath); } catch (error) { if (error.code === 'ENOENT') return null; throw invalid('无法读取本机配置'); }
  try {
    const config = ordinaryFile(configPath, '本机配置', 16 * 1024);
    const controller = validate(JSON.parse(config.bytes.toString('utf8')));
    return Object.freeze({ ...controller, configPath, configSHA256: sha256(config.bytes) });
  } catch (error) { if (error.message.startsWith('固定运行版本配置无效')) throw error; throw invalid('无法核对本机配置与固定文件'); }
}

/** No backend credentials, Node hooks or npm configuration cross this boundary. */
export function controllerEnvironment(environment = process.env) {
  return Object.fromEntries(Object.entries(environment).filter(([key, value]) => environmentKeys.has(key.toLowerCase()) && typeof value === 'string'));
}

export function startDevRuntimeController(controller, { spawnImpl = spawn, environment = process.env } = {}) {
  // Check again immediately before delegation; do not accept a replaced config.
  const config = ordinaryFile(controller.configPath, '本机配置', 16 * 1024);
  if (sha256(config.bytes) !== controller.configSHA256) throw invalid('本机配置在启动前发生变化');
  const pinned = validate(JSON.parse(config.bytes.toString('utf8')));
  const args = [pinned.entrypoint, 'run', '--plan', pinned.plan, '--plan-sha', pinned.planSHA256, '--release', 'candidate'];
  const child = spawnImpl(process.execPath, args, { cwd: pinned.directory, env: controllerEnvironment(environment), windowsHide: true, shell: false, stdio: 'inherit' });
  let exited = false;
  let requested = false;
  const closed = new Promise((resolve, reject) => {
    child.once('error', error => { exited = true; reject(error); });
    child.once('exit', (code, signal) => { exited = true; resolve({ code: code ?? 1, signal }); });
  });
  const stopPath = path.join(pinned.directory, 'supervisor-stop.json');
  return {
    child,
    closed,
    requestStop(signal) {
      if (!['SIGINT', 'SIGTERM'].includes(signal)) throw new Error('固定运行版本只接受 SIGINT 或 SIGTERM 停止请求');
      if (exited || requested) return false;
      try { writeFileSync(stopPath, JSON.stringify({ version: 1, requestedAt: new Date().toISOString(), signal, supervisorPid: child.pid }, null, 2) + '\n', { flag: 'wx', mode: 0o600 }); }
      catch (error) { if (error.code !== 'EEXIST') throw error; ordinaryFile(stopPath, '停止标记', 16 * 1024); }
      requested = true;
      return true;
    },
  };
}
