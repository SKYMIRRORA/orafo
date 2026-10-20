import { createServer } from "node:http";
import { mockImage } from "./lib/png.mjs";

const SEEDREAM_MODEL = "doubao-seedream-5-0-pro-260628";

// HTTP 200. MiniMax decodeMiniMaxImages maps a non-zero base_resp.status_code
// to confirmed_failed (MINIMAX_STATUS_1004). The same body has no data array,
// so Seedream decodeSeedreamReferenceResponse also returns confirmed_failed.
const REJECTION = {
  id: "mock-rejected",
  base_resp: { status_code: 1004, status_msg: "invalid params" },
};

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function posterPlan(count) {
  return {
    title: "模拟方案",
    points: ["要点"],
    pages: Array.from({ length: count }, (_, index) => ({
      role: index === 0 ? "cover" : "page",
      title: index === 0 ? "封面" : `第${index + 1}页`,
      prompt: `模拟画面${index + 1}`,
      caption: "",
    })),
  };
}

function filmSeconds(mode, count) {
  if (mode === "video" && count === 4) return 4;
  if (mode === "story" && (count === 6 || count === 12)) return 5;
  if (mode === "story" && count === 15) return 6;
  return 0;
}

function filmPlan(mode, count) {
  return {
    title: "模拟短片",
    synopsis: "一段梗概",
    characters: [{ name: "阿禾", prompt: "年轻旅人" }],
    scenes: [{ name: "渡口", prompt: "黄昏的河岸" }],
    shots: Array.from({ length: count }, (_, index) => ({
      title: "",
      prompt: `模拟画面${index + 1}`,
      line: "",
      speaker: "旁白",
      duration: filmSeconds(mode, count),
    })),
  };
}

function markers(prompt) {
  const text = String(prompt ?? "");
  return {
    slow: text.includes("[[slow]]"),
    fail: text.includes("[[fail]]") && !text.includes("[[fail-once]]"),
    failOnce: text.includes("[[fail-once]]"),
  };
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    req.on("data", (chunk) => chunks.push(chunk));
    req.on("end", () => {
      const raw = Buffer.concat(chunks).toString("utf8");
      if (!raw) {
        resolve({});
        return;
      }
      try {
        resolve(JSON.parse(raw));
      } catch (error) {
        reject(error);
      }
    });
    req.on("error", reject);
  });
}

function send(res, status, body) {
  const raw = JSON.stringify(body);
  res.writeHead(status, {
    "content-type": "application/json; charset=utf-8",
    "content-length": Buffer.byteLength(raw),
  });
  res.end(raw);
}

function authorized(req) {
  return /^Bearer \S+/.test(req.headers.authorization ?? "");
}

export function startMockProviders(options = {}) {
  const port = options.port ?? 8799;
  const slowMs = options.slowMs ?? 6000;
  const log = { minimax: [], seedream: [], text: [] };
  const failedOnce = new Set();
  let sequence = 0;

  const snapshot = () => ({
    minimax: log.minimax.map((item) => ({ ...item })),
    seedream: log.seedream.map((item) => ({ ...item })),
    text: log.text.map((item) => ({ ...item })),
  });

  const server = createServer(async (req, res) => {
    try {
      const url = new URL(req.url ?? "/", "http://127.0.0.1");
      if (req.method === "GET" && url.pathname === "/__mock/requests") {
        send(res, 200, snapshot());
        return;
      }
      if (req.method === "POST" && url.pathname === "/__mock/reset") {
        log.minimax.length = 0;
        log.seedream.length = 0;
        log.text.length = 0;
        send(res, 200, { ok: true });
        return;
      }
      if (req.method !== "POST" || (url.pathname !== "/v1/image_generation" && url.pathname !== "/api/v3/images/generations" && url.pathname !== "/v1/chat/completions")) {
        send(res, 404, { error: "not_found" });
        return;
      }
      if (!authorized(req)) {
        send(res, 401, { error: "unauthorized" });
        return;
      }
      const body = await readBody(req);
      if (url.pathname === "/v1/chat/completions") {
        const messages = Array.isArray(body.messages) ? body.messages : [];
        const prompt = [body.prompt, ...messages.map((message) => (message && typeof message.content === "string" ? message.content : ""))].filter(Boolean).join("\n");
        log.text.push({ prompt, at: Date.now() });
        const posterMarked = /\[\[poster-plan:(1|4|6|9)\]\]/.exec(prompt);
        const filmMarked = /\[\[film-plan:(video|story):(\d+)\]\]/.exec(prompt);
        const filmLength = filmMarked ? filmSeconds(filmMarked[1], Number(filmMarked[2])) : 0;
        const content = posterMarked
          ? JSON.stringify(posterPlan(Number(posterMarked[1])))
          : filmLength
            ? JSON.stringify(filmPlan(filmMarked[1], Number(filmMarked[2])))
            : "ok";
        send(res, 200, {
          id: "mock-text",
          choices: [{ message: { role: "assistant", content }, finish_reason: "stop" }],
          usage: { prompt_tokens: 12, completion_tokens: 40 },
        });
        return;
      }
      if (url.pathname === "/v1/image_generation") {
        const prompt = String(body.prompt ?? "");
        const width = Number(body.width);
        const height = Number(body.height);
        if (!Number.isInteger(width) || !Number.isInteger(height) || width < 1 || height < 1 || width > 4096 || height > 4096) {
          send(res, 400, { error: "bad_size" });
          return;
        }
        log.minimax.push({ prompt, width, height, at: Date.now() });
        const flag = markers(prompt);
        if (flag.slow) await delay(slowMs);
        if (flag.fail || (flag.failOnce && !failedOnce.has(prompt))) {
          if (flag.failOnce) failedOnce.add(prompt);
          send(res, 200, REJECTION);
          return;
        }
        sequence += 1;
        send(res, 200, {
          id: `mock-${sequence}`,
          data: { image_base64: [mockImage(width, height, prompt).toString("base64")] },
          base_resp: { status_code: 0, status_msg: "success" },
        });
        return;
      }
      const prompt = String(body.prompt ?? "");
      const size = String(body.size ?? "");
      const images = Array.isArray(body.image) ? body.image.length : body.image ? 1 : 0;
      log.seedream.push({ prompt, size, images, at: Date.now() });
      const match = /^(\d+)x(\d+)$/.exec(size);
      const width = match ? Number(match[1]) : 0;
      const height = match ? Number(match[2]) : 0;
      if (!width || !height || width > 4096 || height > 4096) {
        send(res, 400, { error: "bad_size" });
        return;
      }
      const flag = markers(prompt);
      if (flag.slow) await delay(slowMs);
      if (flag.fail || (flag.failOnce && !failedOnce.has(prompt))) {
        if (flag.failOnce) failedOnce.add(prompt);
        send(res, 200, REJECTION);
        return;
      }
      send(res, 200, {
        model: SEEDREAM_MODEL,
        data: [{ b64_json: mockImage(width, height, prompt || size).toString("base64") }],
      });
    } catch {
      if (!res.headersSent) send(res, 400, { error: "bad_request" });
    }
  });

  return new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(port, "127.0.0.1", () => {
      const address = server.address();
      resolve({
        url: `http://127.0.0.1:${address.port}`,
        requests: snapshot,
        reset() {
          log.minimax.length = 0;
          log.seedream.length = 0;
          log.text.length = 0;
        },
        close() {
          return new Promise((done, fail) => {
            server.close((error) => (error ? fail(error) : done()));
            server.closeAllConnections?.();
          });
        },
      });
    });
  });
}
