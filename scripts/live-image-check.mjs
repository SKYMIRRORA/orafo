import { spawn } from "node:child_process";
import { mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { readLocalEnv } from "./init-local-env.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const evidence = path.join(root, "evidence", "m1-live-image-20261014");
mkdirSync(evidence, { recursive: true });

const fileEnv = readLocalEnv();
const modelKey = (key) => key === "ORAFO_ALLOW_HTTP_PROVIDER" || /^ORAFO_(TEXT|IMAGE|VIDEO|TTS|ASR)_/.test(key);
const env = { ...process.env };
for (const key of Object.keys(env)) {
  if (modelKey(key)) delete env[key];
}
for (const [key, value] of Object.entries(fileEnv)) {
  if (modelKey(key)) env[key] = value;
}
env.ORAFO_LIVE_IMAGE_CHECK = "1";
env.ORAFO_LIVE_IMAGE_DIR = evidence;

console.log("live image check: two provider calls, writing evidence/m1-live-image-20261014");

const child = spawn("go", ["test", "./internal/gateway/", "-run", "TestLiveImage", "-count=1", "-timeout", "10m", "-v"], {
  cwd: path.join(root, "backend"),
  env,
  stdio: "inherit",
});

child.on("exit", (code) => {
  process.exitCode = code ?? 1;
});
