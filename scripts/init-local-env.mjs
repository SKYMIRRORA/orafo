import { randomBytes } from "node:crypto";
import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseEnvFile, serializeEnvFile } from "./lib/env-file.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const envPath = path.join(root, "backend", ".env.local");
export const examplePath = path.join(root, "backend", ".env.example");
const envDir = path.join(root, "backend", "envs");

const MODEL_PREFIXES = ["ORAFO_TEXT_", "ORAFO_IMAGE_", "ORAFO_VIDEO_", "ORAFO_TTS_", "ORAFO_ASR_", "ORAFO_DECISION_", "ORAFO_DASHSCOPE_", "ORAFO_DICTATION_", "ORAFO_QWEN_IMAGE_", "ORAFO_AUDIO_MINIMAX_"];
const MODEL_EXTRA = ["ORAFO_ALLOW_HTTP_PROVIDER"];

function containerEnv(name) {
  const result = spawnSync("docker", ["inspect", name, "--format", "{{json .Config.Env}}"], { encoding: "utf8" });
  if (result.status !== 0) return {};
  try {
    const list = JSON.parse(result.stdout.trim());
    return parseEnvFile(list.join("\n"));
  } catch {
    return {};
  }
}

function isModelKey(key) {
  return MODEL_EXTRA.includes(key) || MODEL_PREFIXES.some((prefix) => key.startsWith(prefix));
}

function exampleText() {
  return existsSync(examplePath) ? readFileSync(examplePath, "utf8") : "";
}

function replaceAssignment(text, key, value) {
  const rendered = /[\s"'#]/.test(value) ? `${key}="${String(value).replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"` : `${key}=${value}`;
  const pattern = new RegExp(`^${key}=.*$`, "m");
  if (pattern.test(text)) return text.replace(pattern, () => rendered);
  return `${text.replace(/\s*$/, "")}\n${rendered}\n`;
}

function generatedSecrets(password) {
  return {
    POSTGRES_PASSWORD: password,
    DATABASE_URL: `postgres://orafo:${password}@127.0.0.1:55432/orafo?sslmode=disable`,
    ORAFO_DATA_DIR: path.join(root, "backend", ".data", "assets"),
  };
}

export function initLocalEnv({ force = false } = {}) {
  // Existing operator configuration remains byte-for-byte unchanged. Adding
  // an example key never authorizes a new capability or overrides a fragment.
  if (existsSync(envPath) && !force) return { created: false, models: 0, added: [] };
  const password = randomBytes(32).toString("base64url");
  let text = exampleText();
  if (!text.trim()) {
    text = "# Local secrets for the Go backend. Never commit this file.\n" + serializeEnvFile({
      TEMPORAL_ADDRESS: "127.0.0.1:7240", TEMPORAL_NAMESPACE: "default", ORAFO_API_ADDR: "127.0.0.1:8790",
      ORAFO_ALLOWED_ORIGINS: "http://localhost:5173,http://127.0.0.1:5173,http://localhost:5174,http://127.0.0.1:5174",
      ORAFO_COOKIE_SECURE: "false",
    });
  }
  for (const [key, value] of Object.entries(generatedSecrets(password))) text = replaceAssignment(text, key, value);
  const values = parseEnvFile(text);
  const studio = containerEnv("orafo-studio-api-1");
  const graphic = containerEnv("orafo-private-graphic-v31-20261011-api");
  let models = 0;
  for (const [key, value] of Object.entries(studio)) {
    if (!isModelKey(key) || key.startsWith("ORAFO_IMAGE_EDIT_")) continue;
    values[key] = value;
    models += 1;
  }
  for (const [key, value] of Object.entries(graphic)) {
    if (!key.startsWith("ORAFO_IMAGE_EDIT_")) continue;
    values[key] = value;
    models += 1;
  }
  // Importing TTS or decision configuration does not authorize decision calls.
  values.ORAFO_DECISION_ENABLED = "false";
  const billingHints = [
    "",
    "# Dual-billing helpers are source-only; production uses the original single channel.",
    "# A second-track key does not authorize fallback, a new model, or an extra provider request.",
    "# Keep the explicitly configured original *_API_KEY / *_ENDPOINT / *_MODEL.",
    "# See docs/studio/provider-integrations.md for the pending Run/quote/receipt admission.",
  ].join("\n");
  for (const [key, value] of Object.entries(values)) {
    if (parseEnvFile(text)[key] !== value) text = replaceAssignment(text, key, value);
  }
  writeFileSync(envPath, (text.endsWith("\n") ? text : `${text}\n`) + billingHints + "\n", { encoding: "utf8" });
  return { created: true, models, added: [] };
}

export function readLocalEnv() {
  const values = {};
  if (existsSync(envDir)) {
    for (const name of readdirSync(envDir).filter(item => item.endsWith(".env") && !item.endsWith(".example")).sort()) {
      Object.assign(values, parseEnvFile(readFileSync(path.join(envDir, name), "utf8")));
    }
  }
  Object.assign(values, parseEnvFile(readFileSync(envPath, "utf8")));
  if (values.ORAFO_DATA_DIR && !path.isAbsolute(values.ORAFO_DATA_DIR)) {
    values.ORAFO_DATA_DIR = path.resolve(root, values.ORAFO_DATA_DIR);
  }
  return values;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const force = process.argv.includes("--force");
  const result = initLocalEnv({ force });
  if (result.created) console.log(`已写入 backend/.env.local，复制了 ${result.models} 个模型变量。`);
  else console.log("backend/.env.local 已存在，未改动。需要重新生成时加 --force。");
}
