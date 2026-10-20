import { spawn, spawnSync } from "node:child_process";
import { createConnection } from "node:net";
import { existsSync, mkdirSync, readFileSync, writeFileSync, openSync, closeSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { readLocalEnv } from "./init-local-env.mjs";
import { CREATION_MOCK_KEY, startCreationChainMock } from "./mock-creation-chain.mjs";
import { creationVolume, creationOwnerLabel, creationVolumeOwnerLabel, hasCreationHistory, assertCreationStorage, assertCreationVolume, assertMissingDatabaseMayBeCreated, dockerObjectMissing, namespaceExists } from "./lib/creation-storage-guard.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const creationChainConfig = { root, directory: path.join(root, ".local/creation-chain-20261018"), container: "orafo-creation-chain-20261018", database: "orafo_creation_chain", namespace: "orafo-creation-chain-20261018", pgPort: 55441, apiPort: 8793, mockPort: 8809 };
export const creationChainLiveConfig = { ...creationChainConfig, directory: path.join(creationChainConfig.directory, "live"), database: "orafo_creation_chain_live", namespace: "orafo-creation-chain-live-20261018", apiPort: 8794, mockPort: null };
const configFor = live => live ? creationChainLiveConfig : creationChainConfig;
export function creationChainEnv({ live = false } = {}) {
  const config = configFor(live), local = readLocalEnv(), env = { ...local };
  // Never inherit a paid channel from the shell. Live explicitly reuses only
  // the configured channels in readLocalEnv; it never saves another key copy.
  for (const key of new Set([...Object.keys(process.env), ...Object.keys(env)])) if (/^ORAFO_(TEXT|IMAGE|VIDEO|TTS|ASR|DICTATION)_/.test(key) || /(?:API_KEY|SECRET|TOKEN|PASSWORD)/.test(key)) env[key] = "";
  const provider = `http://127.0.0.1:${config.mockPort}`;
  const channels = live ? Object.fromEntries(Object.entries(local).filter(([key]) => /^ORAFO_(TEXT|IMAGE|VIDEO|TTS)_/.test(key))) : {
    ORAFO_TEXT_ENDPOINT: `${provider}/v1/chat/completions`, ORAFO_TEXT_MODEL: "creation-fixture-text", ORAFO_TEXT_API_KEY: CREATION_MOCK_KEY,
    ORAFO_IMAGE_ENDPOINT: `${provider}/v1/image_generation`, ORAFO_IMAGE_MODEL: "image-01", ORAFO_IMAGE_API_KEY: CREATION_MOCK_KEY, ORAFO_IMAGE_PROTOCOL: "minimax", ORAFO_IMAGE_RESPONSE_FORMAT: "base64",
    ORAFO_IMAGE_EDIT_ENDPOINT: `${provider}/api/v3/images/generations`, ORAFO_IMAGE_EDIT_MODEL: "doubao-seedream-5-0-pro-260628", ORAFO_IMAGE_EDIT_PROTOCOL: "seedream-5-pro", ORAFO_IMAGE_EDIT_API_KEY: CREATION_MOCK_KEY,
    ORAFO_VIDEO_ENDPOINT: provider, ORAFO_VIDEO_MODEL: "MiniMax-H3", ORAFO_VIDEO_PROVIDER: "minimax", ORAFO_VIDEO_API_KEY: CREATION_MOCK_KEY,
    ORAFO_TTS_ENDPOINT: provider, ORAFO_TTS_MODEL: "qwen3-tts-flash", ORAFO_TTS_PROVIDER: "dashscope", ORAFO_TTS_API_KEY: CREATION_MOCK_KEY, ORAFO_TTS_VOICE: "Cherry",
  };
  const result = { ...env, ...channels, DATABASE_URL: `postgres://orafo:creation_chain_fixture@127.0.0.1:${config.pgPort}/${config.database}?sslmode=disable`, POSTGRES_PASSWORD: "creation_chain_fixture", TEMPORAL_ADDRESS: "127.0.0.1:7240", TEMPORAL_NAMESPACE: config.namespace,
    ORAFO_PROFILE: "test", ORAFO_DEV_MEMBERSHIP_USER: "", ORAFO_API_ADDR: `127.0.0.1:${config.apiPort}`, ORAFO_ALLOWED_ORIGINS: live ? "http://localhost:5189,http://127.0.0.1:5189" : "http://localhost:5188,http://127.0.0.1:5188", ORAFO_DATA_DIR: path.join(config.directory, "assets"), ORAFO_MIGRATIONS_DIR: path.join(root, "backend/migrations"), ORAFO_DEV_CAP_IMAGES: live ? "10" : "40", ORAFO_ALLOW_HTTP_PROVIDER: live ? "false" : "true", ORAFO_FIXTURE_MEDIA_DOWNLOAD_ORIGIN: live ? "" : provider };
  if (live) validateCreationLiveEnv(result);
  return result;
}
export function validateCreationLiveEnv(env) {
  const expected = { TEXT: ["MiniMax-M3", ["api.minimaxi.com", "api.minimax.cn", "api.minimax.io"]], IMAGE: ["image-01", ["api.minimaxi.com", "api.minimax.cn", "api.minimax.io"]], IMAGE_EDIT: ["doubao-seedream-5-0-pro-260628", ["ark.cn-beijing.volces.com"]], VIDEO: ["MiniMax-H3", ["api.minimaxi.com", "api.minimax.cn", "api.minimax.io"]], TTS: ["qwen3-tts-flash", ["dashscope.aliyuncs.com"]] };
  for (const [channel, [model, hosts]] of Object.entries(expected)) {
    const prefix = `ORAFO_${channel}_`;
    let endpoint; try { endpoint = new URL(env[prefix + "ENDPOINT"]); } catch { throw new Error(`live ${channel} endpoint is not configured`); }
    if (endpoint.protocol !== "https:" || !hosts.includes(endpoint.hostname) || endpoint.username || endpoint.password || !env[prefix + "API_KEY"] || env[prefix + "MODEL"] !== model) throw new Error(`live ${channel} requires its existing verified HTTPS channel and supported model; no request sent`);
  }
  if (env.ORAFO_IMAGE_PROTOCOL !== "minimax" || env.ORAFO_IMAGE_EDIT_PROTOCOL !== "seedream-5-pro" || env.ORAFO_VIDEO_PROVIDER !== "minimax" || env.ORAFO_TTS_PROVIDER !== "dashscope") throw new Error("live provider protocols do not match implemented adapters; no request sent");
}
const run = (command, args, options = {}) => spawnSync(command, args, { encoding: "utf8", windowsHide: true, ...options });
const checked = (command, args, label) => { const result = run(command, args); if (result.status !== 0) throw new Error(`${label} failed (${result.status}); no environment values emitted`); return result.stdout.trim(); };
export async function prepareCreationChainEnvironment({ live = false } = {}) {
  const c = configFor(live);
  const historicalMetadata = hasCreationHistory([c.directory], existsSync);
  const allHistoricalMetadata = hasCreationHistory([creationChainConfig.directory, creationChainLiveConfig.directory, path.join(root, '.local/continuity-chain-20261018')], existsSync);
  const inspected = run("docker", ["inspect", c.container]);
  if (inspected.status === 0) assertCreationStorage(JSON.parse(inspected.stdout)[0]);
  else if (!dockerObjectMissing(inspected)) throw new Error('PostgreSQL inspection failed; refusing initialization');
  const temporal = ["exec", "orafo-v1-temporal-1", "temporal", "operator", "namespace"];
  const priorNamespace = namespaceExists(run("docker", [...temporal, "describe", c.namespace, "--address", "127.0.0.1:7233"]));
  if (inspected.status !== 0) {
    if (allHistoricalMetadata || priorNamespace) throw new Error('Historical acceptance exists without its PostgreSQL container; refusing fresh creation');
    for (const namespace of [creationChainConfig.namespace, creationChainLiveConfig.namespace, 'orafo-continuity-chain-live-20261018'].filter(name => name !== c.namespace)) {
      if (namespaceExists(run('docker', [...temporal, 'describe', namespace, '--address', '127.0.0.1:7233']))) throw new Error('A related historical namespace exists without PostgreSQL; refusing fresh creation');
    }
    const volume = run('docker', ['volume', 'inspect', creationVolume]);
    if (volume.status === 0) { assertCreationVolume(JSON.parse(volume.stdout)[0]); throw new Error('Owned durable volume exists without its container; explicit recovery required'); }
    if (!dockerObjectMissing(volume)) throw new Error('Volume inspection failed; refusing initialization');
    checked('docker', ['volume', 'create', '--label', creationOwnerLabel.join('='), '--label', creationVolumeOwnerLabel.join('='), creationVolume], 'owned durable PostgreSQL volume creation');
    assertCreationVolume(JSON.parse(checked('docker', ['volume', 'inspect', creationVolume], 'owned volume verification'))[0]);
    checked("docker", ["run", "-d", "--name", c.container, "--label", "orafo.creation-chain=20261018", "-p", `127.0.0.1:${c.pgPort}:5432`, "--mount", `type=volume,source=${creationVolume},target=/var/lib/postgresql`, "-e", "POSTGRES_USER=orafo", "-e", "POSTGRES_PASSWORD=creation_chain_fixture", "-e", `POSTGRES_DB=${creationChainConfig.database}`, "postgres:18.6-alpine"], "isolated PostgreSQL creation");
    assertCreationStorage(JSON.parse(checked('docker', ['inspect', c.container], 'created PostgreSQL verification'))[0]);
  } else {
    assertCreationVolume(JSON.parse(checked('docker', ['volume', 'inspect', creationVolume], 'owned volume verification'))[0]);
  }
  for (let i = 0; i < 40; i++) {
    if (run("docker", ["exec", c.container, "pg_isready", "-U", "orafo", "-d", c.database]).status === 0) break;
    if (i === 39) throw new Error("isolated PostgreSQL did not become ready");
    await new Promise(resolve => setTimeout(resolve, 500));
  }
  const found = checked("docker", ["exec", c.container, "psql", "-U", "orafo", "-d", "postgres", "-tAc", `SELECT 1 FROM pg_database WHERE datname='${c.database}'`], "database lookup");
  assertMissingDatabaseMayBeCreated({ found, historicalMetadata, namespaceExists: priorNamespace });
  if (historicalMetadata && !priorNamespace) throw new Error('Historical acceptance namespace is missing; explicit recovery required');
  if (found !== '1') checked('docker', ['exec', c.container, 'createdb', '-U', 'orafo', c.database], 'new database creation');
  const env = creationChainEnv({ live });
  mkdirSync(env.ORAFO_DATA_DIR, { recursive: true });
  if (!live) writeFileSync(path.join(c.directory, "runtime-env.json"), JSON.stringify(env, null, 2));
  else writeFileSync(path.join(c.directory, "prepared.json"), JSON.stringify({ apiPort: c.apiPort, webPort: 5189, database: c.database, namespace: c.namespace, providerKeysPersisted: false, allowedInitialImages: 10, imageCapEnforcement: "ORAFO_DEV_CAP_IMAGES=10", allowedVideoRequests: 7, allowedSpeechRequests: 3, mediaRequestCountEnforcement: "acceptance runner journal, not a global backend quota", started: false, simulated: false }, null, 2));
  if (!priorNamespace) checked("docker", [...temporal, "create", c.namespace, "--address", "127.0.0.1:7233"], "isolated Temporal namespace creation");
  process.stdout.write(`Creation-chain ${live ? "live" : "mock"} PostgreSQL ready on ${c.pgPort}; namespace ${c.namespace}; ${live ? "provider keys kept in memory only" : "env file in dedicated .local directory"}\n`);
  return env;
}
async function portFree(port) {
  return new Promise(resolve => { const socket = createConnection({ port, host: "127.0.0.1" }); socket.once("connect", () => { socket.destroy(); resolve(false); }); socket.once("error", () => resolve(true)); });
}
export async function launchCreationChain({ build = true, live = false } = {}) {
  const c = configFor(live);
  if (!await portFree(c.apiPort) || c.mockPort && !await portFree(c.mockPort)) throw new Error("dedicated API/mock port occupied; no existing service was stopped");
  const env = await prepareCreationChainEnvironment({ live });
  const bin = path.join(c.directory, "bin"); mkdirSync(bin, { recursive: true });
  if (build) {
    const built = run("go", ["build", "-o", bin + path.sep, "./cmd/api", "./cmd/worker"], { cwd: path.join(root, "backend") });
    if (built.status !== 0) { writeFileSync(path.join(c.directory, "build.log"), `${built.stdout}\n${built.stderr}`); throw new Error("Go build failed; inspect dedicated build.log"); }
  }
  const mock = live ? null : await startCreationChainMock({ port: c.mockPort, fixtureDir: path.join(c.directory, "fixtures") });
  const children = [], suffix = process.platform === "win32" ? ".exe" : "";
  for (const name of ["api", "worker"]) {
    const stream = openSync(path.join(c.directory, `${name}.log`), "a");
    const child = spawn(path.join(bin, name + suffix), [], { cwd: path.join(root, "backend"), env: { ...process.env, ...env }, windowsHide: true, stdio: ["ignore", stream, stream] });
    closeSync(stream); children.push({ name, child });
    child.once("exit", code => process.stdout.write(`Creation-chain ${name} exited ${code}\n`));
  }
  writeFileSync(path.join(c.directory, "processes.json"), JSON.stringify({ supervisorPid: process.pid, apiPid: children[0].child.pid, workerPid: children[1].child.pid, api: `http://127.0.0.1:${c.apiPort}`, mock: mock?.url ?? null, namespace: c.namespace, simulated: !live }, null, 2));
  const stop = async () => { for (const { child } of children) child.kill("SIGTERM"); await mock?.close(); process.exit(0); };
  for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => { void stop(); });
  process.stdout.write(`Creation-chain ${live ? "live" : "mock"} API ${c.apiPort}${live ? "" : `, mock ${c.mockPort}`}; dedicated supervisor ${process.pid}; existing services untouched\n`);
  return { env, mock, children };
}
// Only this launcher's manifest and exact dedicated executable paths authorize
// stopping processes. Database/Temporal and all other listeners stay running.
export function stopCreationChain({ live = false } = {}) {
  const c = configFor(live), manifestPath = path.join(c.directory, "processes.json");
  if (!existsSync(manifestPath)) throw new Error("no dedicated process manifest; refusing to stop anything");
  const manifest = JSON.parse(readFileSync(manifestPath, "utf8"));
  const own = [[manifest.apiPid, path.join(c.directory, "bin/api.exe"), false], [manifest.workerPid, path.join(c.directory, "bin/worker.exe"), false], [manifest.supervisorPid, process.execPath, true]];
  if (process.platform !== "win32") throw new Error("stop helper currently verifies Windows process identity only");
  const quote = value => `'${String(value).replaceAll("'", "''")}'`;
  for (const [pid, expectedPath, supervisor] of own) {
    if (!Number.isSafeInteger(pid) || pid < 1 || pid === process.pid) throw new Error("invalid dedicated process identity");
    const supervisorCheck = supervisor ? `if ($taskProcess.CommandLine -notmatch 'creation-chain-env[.]mjs') { exit 13 }; $taskLive = $taskProcess.CommandLine -match '(?:^|\\s)--live(?:\\s|$)'; if ($taskLive -ne $${live ? "true" : "false"}) { exit 14 };` : "";
    const script = `$taskProcess = Get-CimInstance Win32_Process -Filter 'ProcessId = ${pid}'; if ($null -eq $taskProcess) { exit 0 }; if ($taskProcess.ExecutablePath -ne ${quote(expectedPath)}) { exit 12 }; ${supervisorCheck} Stop-Process -Id ${pid} -ErrorAction Stop`;
    const result = run("powershell.exe", ["-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script]);
    if (result.status !== 0) throw new Error("dedicated process identity did not match; no unrelated process was stopped");
  }
  process.stdout.write("Stopped only verified creation-chain API/worker/supervisor; database and shared services retained\n");
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const live = process.argv.includes("--live");
  try { if (process.argv.includes("--stop")) stopCreationChain({ live }); else if (process.argv.includes("--prepare-only")) await prepareCreationChainEnvironment({ live }); else await launchCreationChain({ build: !process.argv.includes("--no-build"), live }); }
  catch (error) { process.stderr.write(`${error.message}\n`); process.exitCode = 1; }
}
