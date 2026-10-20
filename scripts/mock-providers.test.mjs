import assert from "node:assert/strict";
import { test } from "node:test";
import { startMockProviders } from "./mock-providers.mjs";

const REJECTION = {
  id: "mock-rejected",
  base_resp: { status_code: 1004, status_msg: "invalid params" },
};

function pngSize(buffer) {
  assert.equal(buffer.subarray(0, 8).toString("hex"), "89504e470d0a1a0a");
  assert.equal(buffer.subarray(12, 16).toString("ascii"), "IHDR");
  return { width: buffer.readUInt32BE(16), height: buffer.readUInt32BE(20) };
}

async function withMock(run) {
  const mock = await startMockProviders({ port: 0, slowMs: 50 });
  try {
    await run(mock);
  } finally {
    await mock.close();
  }
}

async function post(url, path, body) {
  const response = await fetch(url + path, {
    method: "POST",
    headers: { authorization: "Bearer mock-key", "content-type": "application/json" },
    body: JSON.stringify(body),
  });
  const payload = await response.json();
  return { status: response.status, payload };
}

test("MiniMax returns a PNG of the requested size", async () => {
  await withMock(async (mock) => {
    const { status, payload } = await post(mock.url, "/v1/image_generation", { prompt: "雨夜街角", width: 32, height: 16 });
    assert.equal(status, 200);
    assert.equal(payload.base_resp.status_code, 0);
    assert.equal(payload.base_resp.status_msg, "success");
    assert.match(payload.id, /^mock-\d+$/);
    const png = Buffer.from(payload.data.image_base64[0], "base64");
    assert.deepEqual(pngSize(png), { width: 32, height: 16 });
  });
});

test("[[fail-once]] rejects once with the confirmed MiniMax body, then succeeds", async () => {
  await withMock(async (mock) => {
    const prompt = "同一描述 [[fail-once]]";
    const first = await post(mock.url, "/v1/image_generation", { prompt, width: 24, height: 12 });
    assert.equal(first.status, 200);
    assert.deepEqual(first.payload, REJECTION);
    const second = await post(mock.url, "/v1/image_generation", { prompt, width: 24, height: 12 });
    assert.equal(second.status, 200);
    assert.equal(second.payload.base_resp.status_code, 0);
    const png = Buffer.from(second.payload.data.image_base64[0], "base64");
    assert.deepEqual(pngSize(png), { width: 24, height: 12 });
  });
});

test("[[fail]] rejects every time with the same body", async () => {
  await withMock(async (mock) => {
    const prompt = "一直失败 [[fail]]";
    const first = await post(mock.url, "/v1/image_generation", { prompt, width: 8, height: 8 });
    const second = await post(mock.url, "/v1/image_generation", { prompt, width: 8, height: 8 });
    assert.equal(first.status, 200);
    assert.deepEqual(first.payload, REJECTION);
    assert.deepEqual(second.payload, REJECTION);
  });
});

test("[[slow]] waits at least slowMs", async () => {
  await withMock(async (mock) => {
    const started = Date.now();
    const { status } = await post(mock.url, "/v1/image_generation", { prompt: "请慢一点 [[slow]]", width: 8, height: 8 });
    assert.equal(status, 200);
    assert.ok(Date.now() - started >= 50);
  });
});

test("Seedream returns one PNG of the requested size", async () => {
  await withMock(async (mock) => {
    const { status, payload } = await post(mock.url, "/api/v3/images/generations", {
      model: "doubao-seedream-5-0-pro-260628",
      prompt: "同一人物站在圆窗旁",
      size: "64x32",
      output_format: "png",
      response_format: "b64_json",
      watermark: false,
      image: ["data:image/png;base64,aaaa"],
    });
    assert.equal(status, 200);
    assert.equal(payload.model, "doubao-seedream-5-0-pro-260628");
    assert.equal(payload.data.length, 1);
    assert.equal(payload.data[0].url ?? "", "");
    const png = Buffer.from(payload.data[0].b64_json, "base64");
    assert.deepEqual(pngSize(png), { width: 64, height: 32 });
  });
});

test("poster-plan marker returns legal JSON and other text prompts do not", async () => {
  await withMock(async (mock) => {
    const marked = await post(mock.url, "/v1/chat/completions", {
      model: "mock-text",
      messages: [{ role: "user", content: "请写 6 张。[[poster-plan:6]] 只返回 JSON" }],
    });
    assert.equal(marked.status, 200);
    assert.equal(marked.payload.choices[0].finish_reason, "stop");
    const plan = JSON.parse(marked.payload.choices[0].message.content);
    assert.equal(plan.title, "模拟方案");
    assert.deepEqual(plan.points, ["要点"]);
    assert.equal(plan.pages.length, 6);
    assert.equal(plan.pages[0].role, "cover");
    assert.equal(plan.pages[5].role, "page");
    assert.equal(plan.pages[0].prompt, "模拟画面1");
    const plain = await post(mock.url, "/v1/chat/completions", {
      model: "mock-text",
      messages: [{ role: "user", content: "普通文本" }],
    });
    assert.equal(plain.status, 200);
    assert.equal(plain.payload.choices[0].message.content, "ok");
    const image = await post(mock.url, "/v1/image_generation", { prompt: "[[poster-plan:4]]", width: 8, height: 8 });
    assert.equal(image.status, 200);
    assert.equal(image.payload.base_resp.status_code, 0);
  });
});

test("film-plan marker returns legal JSON and other text prompts stay ok", async () => {
  await withMock(async (mock) => {
    const cases = [
      ["[[film-plan:video:4]]", 4, 4],
      ["[[film-plan:story:6]]", 6, 5],
      ["[[film-plan:story:12]]", 12, 5],
      ["[[film-plan:story:15]]", 15, 6],
    ];
    for (const [marker, count, seconds] of cases) {
      const marked = await post(mock.url, "/v1/chat/completions", {
        model: "mock-text",
        messages: [{ role: "user", content: `请写方案。${marker} 只返回 JSON` }],
      });
      assert.equal(marked.status, 200);
      const plan = JSON.parse(marked.payload.choices[0].message.content);
      assert.equal(plan.characters.length, 1);
      assert.equal(plan.scenes.length, 1);
      assert.equal(plan.shots.length, count);
      for (const shot of plan.shots) {
        assert.equal(shot.speaker, "旁白");
        assert.equal(shot.duration, seconds);
        assert.equal(typeof shot.prompt, "string");
        assert.ok(shot.prompt.length > 0);
      }
    }
    const plain = await post(mock.url, "/v1/chat/completions", {
      model: "mock-text",
      messages: [{ role: "user", content: "普通文本" }],
    });
    assert.equal(plain.payload.choices[0].message.content, "ok");
    for (const marker of ["[[film-plan:video:6]]", "[[film-plan:story:4]]", "[[film-plan:story:7]]"]) {
      const wrong = await post(mock.url, "/v1/chat/completions", {
        model: "mock-text",
        messages: [{ role: "user", content: marker }],
      });
      assert.equal(wrong.payload.choices[0].message.content, "ok");
    }
    const poster = await post(mock.url, "/v1/chat/completions", {
      model: "mock-text",
      messages: [{ role: "user", content: "[[poster-plan:4]] 只返回 JSON" }],
    });
    const posterBody = JSON.parse(poster.payload.choices[0].message.content);
    assert.equal(posterBody.pages.length, 4);
    assert.equal(posterBody.shots, undefined);
  });
});

test("requests() records each call and reset() clears the log", async () => {
  await withMock(async (mock) => {
    await post(mock.url, "/v1/image_generation", { prompt: "记下", width: 10, height: 20 });
    await post(mock.url, "/api/v3/images/generations", {
      prompt: "参考",
      size: "16x16",
      image: ["data:image/png;base64,aaaa"],
    });
    const logged = mock.requests();
    assert.equal(logged.minimax.length, 1);
    assert.equal(logged.minimax[0].prompt, "记下");
    assert.equal(logged.minimax[0].width, 10);
    assert.equal(logged.minimax[0].height, 20);
    assert.equal(typeof logged.minimax[0].at, "number");
    assert.equal(logged.seedream.length, 1);
    assert.equal(logged.seedream[0].prompt, "参考");
    assert.equal(logged.seedream[0].size, "16x16");
    assert.equal(logged.seedream[0].images, 1);
    assert.equal(typeof logged.seedream[0].at, "number");
    const listed = await (await fetch(mock.url + "/__mock/requests")).json();
    assert.equal(listed.minimax.length, 1);
    assert.equal(listed.seedream[0].images, 1);
    mock.reset();
    assert.deepEqual(mock.requests(), { minimax: [], seedream: [], text: [] });
    const cleared = await fetch(mock.url + "/__mock/reset", { method: "POST" });
    assert.equal(cleared.status, 200);
    const after = await (await fetch(mock.url + "/__mock/requests")).json();
    assert.deepEqual(after, { minimax: [], seedream: [], text: [] });
  });
});
