import { randomBytes } from "node:crypto";
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseEnvFile, serializeEnvFile } from "./lib/env-file.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const envPath = path.join(root, "backend", ".env.local");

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

export function initLocalEnv({ force = false } = {}) {
  if (existsSync(envPath) && !force) return { created: false, models: 0 };
  const password = randomBytes(32).toString("base64url");
  const dataDir = path.join(root, "backend", ".data", "assets");
  const values = {
    POSTGRES_PASSWORD: password,
    DATABASE_URL: `postgres://orafo:${password}@127.0.0.1:55432/orafo?sslmode=disable`,
    TEMPORAL_ADDRESS: "127.0.0.1:7240",
    TEMPORAL_NAMESPACE: "default",
    ORAFO_API_ADDR: "127.0.0.1:8790",
    ORAFO_ALLOWED_ORIGINS: "http://localhost:5173,http://127.0.0.1:5173,http://localhost:5174,http://127.0.0.1:5174",
    ORAFO_DATA_DIR: dataDir,
    // Local HTTP keeps Secure off. Production behind a TLS-terminating proxy must set true;
    // the API does not trust client X-Forwarded-Proto / Forwarded headers.
    ORAFO_COOKIE_SECURE: "false",
  };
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
  const billingHints = [
    "",
    "# Dual billing (optional second track). Do not invent fake keys — fill when you have them.",
    "# MiniMax: sk-cp- = Token Plan subscription; sk-api- = paygo. Existing ORAFO_*_API_KEY is classified by prefix.",
    "# ORAFO_TEXT_PAYGO_API_KEY=",
    "# ORAFO_IMAGE_PAYGO_API_KEY=",
    "# ORAFO_ASR_PAYGO_API_KEY=",
    "# ORAFO_VIDEO_SUBSCRIPTION_API_KEY=",
    "# ORAFO_AUDIO_MINIMAX_PAYGO_API_KEY=",
    "# DashScope Token Plan: sk-sp- on token-plan host only (never on dashscope.aliyuncs.com).",
    "# ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY=",
    "# ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT=https://token-plan.cn-beijing.maas.aliyuncs.com",
    "# ORAFO_TTS_SUBSCRIPTION_MODEL=qwen-audio-3.0-tts-plus",
    "# ORAFO_DICTATION_SUBSCRIPTION_MODEL=qwen-audio-3.0-asr-flash",
  ].join("\n");
  writeFileSync(envPath, "# Local secrets for the Go backend. Never commit this file.\n# ORAFO_COOKIE_SECURE=false keeps local HTTP cookies working; set true in production HTTPS / reverse-proxy deployments.\n" + serializeEnvFile(values) + billingHints + "\n", { encoding: "utf8" });
  return { created: true, models };
}

export function readLocalEnv() {
  return parseEnvFile(readFileSync(envPath, "utf8"));
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const force = process.argv.includes("--force");
  const result = initLocalEnv({ force });
  if (result.created) console.log(`已写入 backend/.env.local，复制了 ${result.models} 个模型变量。`);
  else console.log("backend/.env.local 已存在，未改动。需要重新生成时加 --force。");
}
