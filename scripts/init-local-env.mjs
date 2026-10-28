import { randomBytes } from "node:crypto";
import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseEnvFile } from "./lib/env-file.mjs";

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

export function missingExampleLines(existing, example) {
  const present = parseEnvFile(existing);
  const lines = [];
  for (const raw of String(example).split(/\r?\n/)) {
    const trimmed = raw.trim();
    if (!trimmed || trimmed.startsWith("#") || !trimmed.includes("=")) continue;
    const key = trimmed.slice(0, trimmed.indexOf("=")).trim();
    if (!key || Object.hasOwn(present, key)) continue;
    lines.push(trimmed);
  }
  return lines;
}

function replaceAssignment(text, key, value) {
  const rendered = /[\s"'#]/.test(value) ? `${key}="${String(value).replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"` : `${key}=${value}`;
  const pattern = new RegExp(`^${key}=.*$`, "m");
  if (pattern.test(text)) return text.replace(pattern, rendered);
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
  const password = randomBytes(32).toString("base64url");
  if (existsSync(envPath) && !force) {
    const existing = readFileSync(envPath, "utf8");
    const missing = missingExampleLines(existing, exampleText());
    if (!missing.length) return { created: false, models: 0, added: [] };
    const eol = existing.includes("\r\n") ? "\r\n" : "\n";
    const prefix = existing.endsWith("\n") ? "" : eol;
    writeFileSync(envPath, `${existing}${prefix}${eol}# 从 backend/.env.example 补上的缺项。示例兑换码和邮箱是假的。${eol}${missing.join(eol)}${eol}`);
    return { created: false, models: 0, added: missing.map(line => line.slice(0, line.indexOf("=")).trim()) };
  }
  let text = exampleText();
  if (!text.trim()) {
    text = "# Local secrets for the Go backend. Never commit this file.\n";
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
  for (const [key, value] of Object.entries(values)) {
    if (parseEnvFile(text)[key] !== value) text = replaceAssignment(text, key, value);
  }
  writeFileSync(envPath, text.endsWith("\n") ? text : `${text}\n`, { encoding: "utf8" });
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
  else if (result.added.length) console.log(`已把 ${result.added.length} 个示例缺项补进 backend/.env.local，未覆盖已有值。`);
  else console.log("backend/.env.local 已存在，未改动。需要重新生成时加 --force。");
}
