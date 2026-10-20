import { createServer } from "node:http";
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { mockImage } from "./lib/png.mjs";

export const CREATION_MOCK_KEY = "creation-chain-fixture-only";
const digest = raw => createHash("sha256").update(raw).digest("hex");
export function creationFilmPlan({ total = 6, start = 0, count = 6, seconds = 5 } = {}) {
  if (![total, start, count, seconds].every(Number.isSafeInteger) || ![6, 60].includes(total) || start < 0 || count !== 6 || start + count > total || ![5, 10].includes(seconds)) throw new Error("unsupported creation fixture range");
  const visualStyle = "二维手绘平涂、深灰细轮廓、统一冷灰雨夜与暖黄灯光";
  const robot = "送货机器人", girl = "女孩", street = "老街", porch = "门廊";
  const character = (identity, silhouette, face, palette, clothing, distinctiveFeatures) => ({ schemaVersion: 1, kind: "character", visualStyle, identity, silhouette, face, palette, clothing, distinctiveFeatures });
  const lamp = { id: "porch_lamp", description: "同一方形黄铜壁灯，乳白玻璃罩", placement: "红门右柱上方，下方同柱固定开关", movable: false, initialState: "off", allowedStates: ["off", "on"] };
  const characters = [
    { name: robot, prompt: "单块方形黑色面窗的灰白送货机器人", filmContinuity: character("同一送货机器人", "矮胖方盒机身、短圆柱双腿", "单块方形黑色面窗、两点蓝光在窗内", "灰白机身、蓝侧板", "背部固定灰色方货箱", ["左肩短天线", "黄色胸前灯"]) },
    { name: girl, prompt: "黄雨衣黑短发女孩", filmContinuity: character("同一九岁女孩", "瘦小、圆脸", "齐刘海黑短发、圆黑眼", "黄色雨衣、黑雨靴", "带帽黄雨衣、帽子放下", ["左袖白色圆补丁"]) },
  ];
  const scenes = [
    { name: street, prompt: "停电暴雨老街无人空镜", filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle, layout: "街道由左通向右，左侧连续屋檐，右侧远处红门", lighting: "停电雨夜冷灰，无路灯发光", landmarks: ["左侧青瓦屋檐", "路中浅水洼"], fixtures: [] } },
    { name: porch, prompt: "红门黄铜壁灯无人空镜，灯未亮", filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle, layout: "红色木门在屏右，右门柱装壁灯，三级灰石阶在门前", lighting: "雨夜冷灰环境光", landmarks: ["红色木门", "三级灰石阶"], fixtures: [lamp] } },
  ];
  const state = (isPorch, lit, pose) => ({ actors: [
    { actorId: robot, position: isPorch ? "门左石阶下" : "街道中稍前", pose: "双臂自然下垂站立", facing: "向右", heldFixtureIds: [] },
    { actorId: girl, position: isPorch ? "门右柱开关旁" : "街道中稍后", pose, facing: "向右", heldFixtureIds: [] },
  ], fixtures: isPorch ? [{ fixtureId: lamp.id, state: lit ? "on" : "off" }] : [] });
  const shots = Array.from({ length: count }, (_, local) => {
    const i = start + local, isPorch = i >= total / 2, switching = i === total - 2, lit = i === total - 1;
    const startState = state(isPorch, lit, "左手垂在身侧，未碰开关");
    const endState = state(isPorch, lit || switching, switching ? "左手指尖触及右门柱开关" : "左手垂在身侧，未碰开关");
    return { title: `第${i + 1}镜`, prompt: `【模拟内容】${switching ? "女孩在门廊点亮固定壁灯" : lit ? "灯已亮，机器人与女孩道别" : isPorch ? "两人在灯未亮的门廊前停下" : "机器人带女孩沿老街向右前进"}`, characters: [robot, girl], scenes: [isPorch ? porch : street], line: i === 0 ? "我找不到家了。" : i === 1 ? "跟着我。" : switching ? "这次，我给你照亮。" : "", speaker: i === 0 || switching ? girl : robot, duration: seconds,
      filmContinuity: { schemaVersion: 1, kind: "shot", visualStyle, sceneId: isPorch ? porch : street, startState, endState, action: switching ? { actorId: girl, verb: "抬起左手按下右门柱开关，使固定壁灯从未亮变为亮起", target: { kind: "fixture", id: lamp.id }, hand: "left", phase: "complete" } : { actorId: robot, verb: isPorch ? "站立等待" : "向右带路", hand: "none", phase: isPorch ? "hold" : "perform" }, camera: { framing: switching ? "半侧身中近景，完整容纳左手和开关" : "同侧中景", movement: "缓慢同侧横移" }, screenDirection: "由左向右，不越轴", timeJump: false } };
  });
  return { schemaVersion: 2, title: "点灯（模拟验收）", synopsis: "【模拟内容】暴雨停电的老街，送货机器人带迷路女孩回家，女孩为它点亮固定壁灯。", visualStyle, outline: Array.from({ length: total / 6 }, (_, index) => ({ start: index * 6, count: 6, summary: "沿老街回家，在门廊点灯道别" })), characters, scenes, shots };
}

export function createCreationMediaFixtures(directory) {
  mkdirSync(directory, { recursive: true });
  const png = path.join(directory, "mock-frame.png"), video = path.join(directory, "mock-video-5s.mp4"), audio = path.join(directory, "mock-speech-2s.wav");
  if (!existsSync(png)) writeFileSync(png, mockImage(1366, 768, "CREATION CHAIN MOCK"));
  if (!existsSync(video)) execFileSync(process.env.ORAFO_FFMPEG || "ffmpeg", ["-nostdin", "-v", "error", "-y", "-loop", "1", "-i", png, "-t", "5", "-r", "24", "-vf", "drawbox=x=mod(t*180\\,1200):y=650:w=120:h=40:color=yellow@0.8:t=fill", "-an", "-c:v", "libx264", "-preset", "ultrafast", "-threads", "1", "-pix_fmt", "yuv420p", "-movflags", "+faststart", video], { windowsHide: true, timeout: 60_000 });
  if (!existsSync(audio)) execFileSync(process.env.ORAFO_FFMPEG || "ffmpeg", ["-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=24000:duration=2", "-af", "volume=0.03", "-c:a", "pcm_s16le", audio], { windowsHide: true, timeout: 30_000 });
  return { video: readFileSync(video), audio: readFileSync(audio), paths: { png, video, audio } };
}

export async function startCreationChainMock({ port = 8809, fixtureDir = path.resolve(".local/creation-chain-20261018/fixtures") } = {}) {
  const media = createCreationMediaFixtures(fixtureDir);
  const log = { text: [], images: [], videos: [], speech: [], queries: [], downloads: [] };
  const jobs = new Map(), queue = [];
  let sequence = 0;
  const send = (res, status, body) => { const raw = JSON.stringify(body); res.writeHead(status, { "content-type": "application/json", "content-length": Buffer.byteLength(raw) }); res.end(raw); };
  const read = async req => { const chunks = []; let length = 0; for await (const chunk of req) { length += chunk.length; if (length > 48_000_000) throw new Error("fixture request too large"); chunks.push(chunk); } return JSON.parse(Buffer.concat(chunks).toString("utf8") || "{}"); };
  const imagePin = value => { const match = /^data:(image\/(?:png|jpeg));base64,(.*)$/.exec(String(value ?? "")); if (!match) throw new Error("real image data URL required"); const raw = Buffer.from(match[2], "base64"); return { mimeType: match[1], bytes: raw.length, sha256: digest(raw) }; };
  const snapshot = () => ({ fixture: "creation-chain-only", simulated: true, ...log, pendingTextResponses: queue.length });
  const server = createServer(async (req, res) => {
    try {
      const url = new URL(req.url || "/", "http://127.0.0.1"), pathname = url.pathname;
      const base = `http://127.0.0.1:${server.address().port}`;
      if (req.method === "GET" && pathname === "/__mock/requests") return send(res, 200, snapshot());
      if (req.method === "POST" && pathname === "/__mock/plan") { const body = await read(req); if (!Array.isArray(body.responses) || body.responses.length > 30) return send(res, 400, { error: "invalid_plan" }); queue.splice(0, queue.length, ...body.responses); return send(res, 200, { ok: true }); }
      if (req.method === "GET" && pathname.startsWith("/fixtures/")) {
        const audio = /^\/fixtures\/speech-[0-9]+\.wav$/.test(pathname), video = /^\/fixtures\/video-[0-9]+\.mp4$/.test(pathname);
        if (!audio && !video) return send(res, 404, { error: "unknown_fixture" });
        const raw = audio ? media.audio : media.video;
        log.downloads.push({ at: Date.now(), pathname, bytes: raw.length });
        res.writeHead(200, { "content-type": audio ? "audio/wav" : "video/mp4", "content-length": raw.length }); return res.end(raw);
      }
      if (req.headers.authorization !== `Bearer ${CREATION_MOCK_KEY}`) return send(res, 401, { error: "fixture_auth_required" });
      if (req.method === "GET" && pathname.startsWith("/v2/query/video_generation/")) {
        const id = decodeURIComponent(pathname.slice("/v2/query/video_generation/".length)), job = jobs.get(id);
        if (!job) return send(res, 404, { error: "unknown_fixture_ticket" });
        job.queries += 1; log.queries.push({ at: Date.now(), jobId: id, operationId: req.headers["idempotency-key"] });
        return send(res, 200, { task: { id, status: "succeeded", content: { url: `${base}/fixtures/${id}.mp4` }, usage: { output_seconds: 5 } } });
      }
      if (req.method !== "POST") return send(res, 404, { error: "unsupported_fixture_route" });
      const body = await read(req), operationId = req.headers["idempotency-key"], at = Date.now();
      if (pathname === "/v1/chat/completions") {
        const prompt = (body.messages ?? []).map(m => typeof m.content === "string" ? m.content : "").join("\n");
        log.text.push({ at, operationId, prompt });
        const planned = queue.shift();
        const range = /全片(\d+)镜，本次仅第(\d+)至(\d+)镜，每镜(\d+)秒/.exec(prompt);
        const options = range ? { total: Number(range[1]), start: Number(range[2]) - 1, count: Number(range[3]) - Number(range[2]) + 1, seconds: Number(range[4]) } : undefined;
        const text = planned?.text ?? (prompt.includes("[[film-plan:story:6]]") ? JSON.stringify(creationFilmPlan(options)) : "【模拟验收文稿】暴雨停电的老街，送货机器人带迷路女孩回家。女孩在门廊点亮一盏灯。女孩：我找不到家了。机器人：跟着我。女孩：这次，我给你照亮。");
        return send(res, 200, { id: `text-${++sequence}`, choices: [{ message: planned?.message ?? { role: "assistant", content: text }, finish_reason: planned?.message?.tool_calls?.length ? "tool_calls" : "stop" }], usage: { prompt_tokens: 100, completion_tokens: 200 } });
      }
      if (pathname === "/v1/image_generation" || pathname === "/api/v3/images/generations") {
        const seedream = pathname.includes("/api/v3/"), size = /^(\d+)x(\d+)$/.exec(String(body.size ?? ""));
        const width = seedream ? Number(size?.[1]) : Number(body.width), height = seedream ? Number(size?.[2]) : Number(body.height);
        if (!Number.isInteger(width) || !Number.isInteger(height) || width < 1 || height < 1 || width > 4096 || height > 4096) return send(res, 400, { error: "invalid_fixture_dimensions" });
        const refs = seedream ? (Array.isArray(body.image) ? body.image : body.image ? [body.image] : []) : (body.subject_reference ?? []).map(ref => ref.image_file);
        log.images.push({ at, operationId, channel: seedream ? "seedream" : "minimax", prompt: body.prompt, width, height, references: refs.map((ref, index) => ({ index, ...imagePin(ref) })) });
        const encoded = mockImage(width, height, String(body.prompt)).toString("base64");
        return send(res, 200, seedream ? { model: "doubao-seedream-5-0-pro-260628", data: [{ b64_json: encoded }] } : { id: `image-${++sequence}`, data: { image_base64: [encoded] }, base_resp: { status_code: 0, status_msg: "success" } });
      }
      if (pathname === "/v2/video_generation") {
        const texts = (body.content ?? []).filter(item => item.type === "text").map(item => item.text).join("\n"), frames = (body.content ?? []).filter(item => item.type === "image_url");
        if (frames.length !== 1 || frames[0].role !== "first_frame" || body.ratio !== "adaptive" || body.duration !== 5) return send(res, 400, { error: "fixture_requires_reviewed_single_first_frame_and_five_second_request" });
        const id = `video-${++sequence}`; jobs.set(id, { queries: 0 });
        log.videos.push({ at, operationId, jobId: id, prompt: texts, model: body.model, duration: body.duration, resolution: body.resolution, ratio: body.ratio, firstFrame: imagePin(frames[0].image_url?.url) });
        return send(res, 200, { task_id: id, base_resp: { status_code: 0, status_msg: "success" } });
      }
      if (pathname === "/api/v1/services/aigc/multimodal-generation/generation") {
        const id = `speech-${++sequence}`, input = body.input ?? {};
        log.speech.push({ at, operationId, requestId: id, text: input.text, voice: input.voice, model: body.model });
        return send(res, 200, { request_id: id, output: { audio: { url: `${base}/fixtures/${id}.wav` } }, usage: { characters: Array.from(String(input.text ?? "")).length } });
      }
      return send(res, 404, { error: "unsupported_fixture_route" });
    } catch { if (!res.headersSent) send(res, 400, { error: "invalid_fixture_request" }); }
  });
  await new Promise((resolve, reject) => { server.once("error", reject); server.listen(port, "127.0.0.1", resolve); });
  return { url: `http://127.0.0.1:${server.address().port}`, requests: snapshot, fixturePaths: media.paths, close: () => new Promise(resolve => { server.close(resolve); server.closeAllConnections?.(); }) };
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const mock = await startCreationChainMock();
  process.stdout.write(`Creation-chain simulated providers ${mock.url}\n`);
  for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => { void mock.close().then(() => process.exit(0)); });
}
