import { describe, expect, it, vi } from "vitest";
import { createHttp, OrafoApiError } from "./http";
import { cancelFilmExport, downloadFilmExport, downloadFilmSubtitles, downloadFixedFilmSubtitles, filmRenderSchema, getFilmExportStatus, prepareFilmExport, readFilmExportFile, readFixedFilmSubtitles, startFilmExport } from "./film-export";
import { readDownloadHandoffs } from "./transfers";

const ids = Array.from({ length: 6 }, (_, i) => `00000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`);
const [projectId, branchId, exportId, actorId, workspaceId, assetId] = ids;
const digest = "a".repeat(64);
const options = { projectId, branchId, exportId, expectedDurationTick: 30000 };
function planResponse(version = 2) {
  return {
    scope: { userId: actorId, workspaceId }, checkedAt: "2026-10-18T08:00:00Z",
    plan: {
      schemaVersion: version, compilerVersion: `orafo-render-plan-v${version}`, planDigest: digest,
      scope: { projectId, workspaceId, branchId, projectRevision: 8 }, executionProfile: { id: `ffmpeg-timeline-v${version}` },
      output: { mode: "final", width: 1920, height: 1080, frameCount: 750, timebase: 1000, programDurationTick: 30000, outputDurationTick: 30000, videoCodec: "h264", container: "mp4" },
      placeholders: [], captions: [], visuals: Array.from({ length: 6 }, (_, i) => ({ frameStart: i * 125, frameEndExclusive: (i + 1) * 125 })),
    },
  };
}
function receipt(status = "running") { return { id: exportId, status, branchId, planDigest: digest, snapshotRevision: 8 }; }
function transport(handler: (method: string, path: string, body: unknown) => Response) {
  const calls: { method: string; path: string; body: unknown }[] = [];
  const fetchImpl = vi.fn<typeof fetch>(async (url, init) => {
    const call = { method: init?.method ?? "GET", path: String(url), body: init?.body ? JSON.parse(String(init.body)) : undefined };
    calls.push(call); return handler(call.method, call.path, call.body);
  });
  return { http: createHttp({ fetchImpl, retryDelayMs: 0 }), calls };
}
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("server compiled film delivery", () => {
  it("selects the existing version by actual features without fabricating motion/fades", () => {
    expect(filmRenderSchema([])).toBe(2);
    expect(filmRenderSchema([{ visual: {} }])).toBe(3);
    expect(filmRenderSchema([{ visual: {}, audioFades: {} }])).toBe(4);
    expect(filmRenderSchema([{ pictureMotion: {} }])).toBe(5);
    expect(() => filmRenderSchema([{ kind: "graphic" }])).toThrow(OrafoApiError);
  });

  it("gets the fixed 1080 plan and submits only the exact server-derived identity", async () => {
    const { http, calls } = transport(method => json(method === "POST" ? receipt("queued") : calls.length === 1 ? planResponse() : receipt()));
    const prepared = await prepareFilmExport({ ...options, revisions: { projectRevision: 8 } }, http);
    expect(calls[0].path).toContain(`/render-plan?branchId=${branchId}&mode=final&width=1920&height=1080&projectRevision=8`);
    const state = await startFilmExport(prepared, http);
    expect(state.status).toBe("running");
    expect(calls[1]).toEqual({ method: "POST", path: `/api/v1/projects/${projectId}/render`, body: { id: exportId, schemaVersion: 2, branchId, expectedPlanDigest: digest, mode: "final", width: 1920, height: 1080 } });
    expect(calls[2].path).toBe(`/api/v1/projects/${projectId}/render/${exportId}`);
    expect(JSON.stringify(calls[1].body)).not.toContain("visuals");
  });

  it("does not downgrade or send when a compiler returns a different scope/version", async () => {
    const wrong = planResponse(3);
    const { http, calls } = transport(() => json(wrong));
    await expect(prepareFilmExport(options, http)).rejects.toMatchObject({ code: "render_plan_unsupported" });
    expect(calls.filter(c => c.method === "POST")).toHaveLength(0);
  });

  it("rejects the 400ms hole even though the later clip still makes the total 30 seconds", async () => {
    const response = planResponse(); response.plan.visuals[2].frameEndExclusive = 365;
    const { http } = transport(() => json(response));
    await expect(prepareFilmExport(options, http)).rejects.toMatchObject({ code: "render_picture_gap" });
  });

  it("rejects changed duration and placeholders rather than producing a plausible success", async () => {
    const { http } = transport(() => json(planResponse()));
    await expect(prepareFilmExport({ ...options, expectedDurationTick: 29000 }, http)).rejects.toMatchObject({ code: "render_duration_mismatch" });
  });

  it("keeps the original export after a lost response; a 404 does not trigger another POST", async () => {
    const { http, calls } = transport((method, path) => {
      if (path.includes("render-plan")) return json(planResponse());
      if (method === "POST") throw new Error("response lost after admission");
      return json({ code: "not_found", message: "not observed yet" }, 404);
    });
    const prepared = await prepareFilmExport(options, http);
    await expect(startFilmExport(prepared, http)).rejects.toMatchObject({ code: "network" });
    await expect(getFilmExportStatus(prepared, http)).rejects.toMatchObject({ code: "not_found" });
    expect(prepared.request.id).toBe(exportId);
    expect(calls.filter(c => c.method === "POST")).toHaveLength(1);
  });

  it("cancels the original actor/branch/digest and reads the original status", async () => {
    const { http, calls } = transport((method, path) => json(path.includes("render-plan") ? planResponse() : receipt(method === "POST" ? "cancelled" : "cancelled")));
    const prepared = await prepareFilmExport(options, http);
    expect((await cancelFilmExport(prepared, http)).status).toBe("cancelled");
    expect(calls[1]).toEqual({ method: "POST", path: `/api/v1/projects/${projectId}/render-legacy/${exportId}/cancel`, body: { schemaVersion: 2, actorId, workspaceId, branchId, expectedPlanDigest: digest } });
  });

  it("rejects a completed artifact from a different plan", async () => {
    const { http } = transport((_method, path) => json(path.includes("render-plan") ? planResponse() : { ...receipt("succeeded"), planDigest: "b".repeat(64) }));
    const prepared = await prepareFilmExport(options, http);
    await expect(readFilmExportFile(prepared, http)).rejects.toMatchObject({ code: "render_receipt_mismatch" });
  });

  it("downloads only the verified same-origin artifact and checks its bytes", async () => {
    const blob = new Blob(["synthetic transport fixture, not an MP4"], { type: "video/mp4" });
    const hash = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", await blob.arrayBuffer())), v => v.toString(16).padStart(2, "0")).join("");
    const completed = { ...receipt("succeeded"), assetId, url: `/api/v1/assets/${assetId}/file`, report: { width: 1920, height: 1080, durationSeconds: 30, renderPlan: { schemaVersion: 2, planDigest: digest }, output: { size: blob.size, sha256: hash, codec: "h264/aac", container: "mp4" } } };
    const { http, calls } = transport((_method, path) => path.includes("/assets/") ? new Response(blob) : json(path.includes("render-plan") ? planResponse() : completed));
    const prepared = await prepareFilmExport(options, http);
    expect(await (await readFilmExportFile(prepared, http)).text()).toBe(await blob.text());
    expect(calls.at(-1)?.path).toBe(`/api/v1/assets/${assetId}/file`);
    completed.report.output.sha256 = "c".repeat(64);
    await expect(readFilmExportFile(prepared, http)).rejects.toMatchObject({ code: "render_file_mismatch" });
  });

  it("journals only verified browser handoffs and preserves the journal after a rejected file", async () => {
    const blob = new Blob(["synthetic transfer fixture, not an MP4"], { type: "video/mp4" });
    const hash = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", await blob.arrayBuffer())), v => v.toString(16).padStart(2, "0")).join("");
    const completed = { ...receipt("succeeded"), assetId, url: `/api/v1/assets/${assetId}/file`, report: { width: 1920, height: 1080, durationSeconds: 30, renderPlan: { schemaVersion: 2, planDigest: digest }, output: { size: blob.size, sha256: hash, codec: "h264/aac", container: "mp4" } } };
    const { http } = transport((_method, path) => path.includes("/assets/") ? new Response(blob) : path.includes("/subtitles?") ? new Response("") : json(path.includes("render-plan") ? planResponse() : completed));
    const values = new Map<string, string>();
    const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
    const click = vi.fn();
    vi.stubGlobal("window", { localStorage: storage, dispatchEvent: vi.fn() });
    vi.stubGlobal("document", { createElement: () => ({ href: "", download: "", click }) });
    vi.useFakeTimers();
    try {
      const prepared = await prepareFilmExport(options, http);
      await expect(downloadFilmExport(prepared, "样片.mp4", http)).resolves.toBe(true);
      await expect(downloadFixedFilmSubtitles(prepared, "本版.srt", http)).resolves.toBe(true);
      const scope = { workspaceId, userId: actorId };
      expect(readDownloadHandoffs(scope, storage).map(item => ({ name: item.name, state: item.state, source: item.source }))).toEqual([
        { name: "本版.srt", state: "handed_to_browser", source: "subtitle" },
        { name: "样片.mp4", state: "handed_to_browser", source: "film" },
      ]);
      expect(readDownloadHandoffs({ ...scope, userId: ids[5] }, storage)).toEqual([]);
      completed.report.output.sha256 = "c".repeat(64);
      await expect(downloadFilmExport(prepared, "拒绝的文件.mp4", http)).rejects.toMatchObject({ code: "render_file_mismatch" });
      expect(readDownloadHandoffs(scope, storage)).toHaveLength(2);
      expect(click).toHaveBeenCalledTimes(2);
      completed.report.output.sha256 = hash;
      await expect(downloadFilmExport(prepared, "离页后不下载.mp4", http, () => false)).rejects.toThrow("页面已切换");
      await expect(downloadFixedFilmSubtitles(prepared, "离页后不下载.srt", http, () => false)).rejects.toThrow("页面已切换");
      expect(click).toHaveBeenCalledTimes(2);
      expect(readDownloadHandoffs(scope, storage)).toHaveLength(2);
      expect([...values.values()].join("")).not.toContain("blob:");
    } finally {
      vi.runOnlyPendingTimers();
      vi.useRealTimers();
      vi.unstubAllGlobals();
    }
  });

  it("downloads paired subtitles from the original export, never the current project", async () => {
    const completed = { ...receipt("succeeded"), assetId, url: `/api/v1/assets/${assetId}/file`, report: { width: 1920, height: 1080, durationSeconds: 30, renderPlan: { schemaVersion: 2, planDigest: digest }, output: { size: 20, sha256: digest, codec: "h264/aac", container: "mp4" } } };
    let text = "";
    const { http, calls } = transport((_method, path) => path.includes("/subtitles?") ? new Response(text) : json(path.includes("render-plan") ? planResponse() : completed));
    const prepared = await prepareFilmExport(options, http);
    expect(await (await readFixedFilmSubtitles(prepared, http)).text()).toBe("");
    expect(calls.at(-1)?.path).toBe(`/api/v1/projects/${projectId}/render/${exportId}/subtitles?branchId=${branchId}&expectedPlanDigest=${digest}`);
    text = "1\n00:00:00,000 --> 00:00:01,000\nwrong current cue\n\n";
    await expect(readFixedFilmSubtitles(prepared, http)).rejects.toMatchObject({ code: "render_subtitles_mismatch" });
    expect(calls.some(c => c.path.includes("/exports"))).toBe(false);
  });

  it.each(["h264", "h264/opus", "hevc/aac", "aac-lc", ""])("refuses the wrong final sound/video codec proof %s", async codec => {
    const completed = { ...receipt("succeeded"), assetId, url: `/api/v1/assets/${assetId}/file`, report: { width: 1920, height: 1080, durationSeconds: 30, renderPlan: { schemaVersion: 2, planDigest: digest }, output: { size: 20, sha256: digest, codec, container: "mp4" } } };
    const { http, calls } = transport((_method, path) => json(path.includes("render-plan") ? planResponse() : completed));
    const prepared = await prepareFilmExport(options, http);
    await expect(getFilmExportStatus(prepared, http)).rejects.toMatchObject({ code: "render_receipt_mismatch" });
    expect(calls.some(call => call.path.includes("/assets/"))).toBe(false);
  });
});


describe("current-branch subtitle download handoff journal (A21-N03 residual)", () => {
  it("journals byte-backed handed_to_browser after a verified current SRT handoff", async () => {
    const srt = [
      "1",
      "00:00:00,000 --> 00:00:01,000",
      "hello",
      "",
      "2",
      "00:00:01,000 --> 00:00:02,000",
      "world",
      "",
    ].join("\n");
    const exportUrl = `/api/v1/projects/${projectId}/export?format=srt&branchId=${branchId}`;
    const { http } = transport((method, path) => {
      if (method === "POST" && path === `/api/v1/projects/${projectId}/exports`) {
        return json({ url: exportUrl });
      }
      if (method === "GET" && path.startsWith(`/api/v1/projects/${projectId}/export?`)) {
        return new Response(srt, { status: 200, headers: { "Content-Type": "text/plain;charset=utf-8" } });
      }
      return json({ error: "unexpected" }, 500);
    });
    const values = new Map<string, string>();
    const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
    const click = vi.fn();
    vi.stubGlobal("window", { localStorage: storage, dispatchEvent: vi.fn() });
    vi.stubGlobal("document", { createElement: () => ({ href: "", download: "", click }) });
    vi.useFakeTimers();
    try {
      await expect(downloadFilmSubtitles({ projectId, branchId, captionCount: 2, workspaceId, userId: actorId }, () => true, http)).resolves.toBe(true);
      expect(click).toHaveBeenCalledOnce();
      const scope = { workspaceId, userId: actorId };
      const rows = readDownloadHandoffs(scope, storage);
      expect(rows).toHaveLength(1);
      expect(rows[0]).toMatchObject({ projectId, name: "字幕.srt", source: "subtitle", state: "handed_to_browser" });
      expect(rows[0].size).toBeGreaterThan(0);
      expect(readDownloadHandoffs({ ...scope, userId: ids[5] }, storage)).toEqual([]);
    } finally {
      vi.useRealTimers();
      vi.unstubAllGlobals();
    }
  });

  it("does not journal when cue count mismatches (no handoff)", async () => {
    const srt = ["1", "00:00:00,000 --> 00:00:01,000", "only-one", ""].join("\n");
    const exportUrl = `/api/v1/projects/${projectId}/export?format=srt&branchId=${branchId}`;
    const { http } = transport((method, path) => {
      if (method === "POST" && path === `/api/v1/projects/${projectId}/exports`) return json({ url: exportUrl });
      if (method === "GET" && path.startsWith(`/api/v1/projects/${projectId}/export?`)) {
        return new Response(srt, { status: 200, headers: { "Content-Type": "text/plain;charset=utf-8" } });
      }
      return json({ error: "unexpected" }, 500);
    });
    const values = new Map<string, string>();
    const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
    const click = vi.fn();
    vi.stubGlobal("window", { localStorage: storage, dispatchEvent: vi.fn() });
    vi.stubGlobal("document", { createElement: () => ({ href: "", download: "", click }) });
    try {
      await expect(downloadFilmSubtitles({ projectId, branchId, captionCount: 2, workspaceId, userId: actorId }, () => true, http)).resolves.toBe(false);
      expect(click).not.toHaveBeenCalled();
      expect(readDownloadHandoffs({ workspaceId, userId: actorId }, storage)).toEqual([]);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});
