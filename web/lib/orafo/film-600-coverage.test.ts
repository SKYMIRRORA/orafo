import { describe, expect, it, vi } from "vitest";
import { film600Coverage, assertFilm600Assembly, Film600CoverageError } from "./film-600-coverage";
import { filmAssemblyCommands, type FilmTimelineInput } from "./timeline";
import { prepareFilmExport, startFilmExport } from "./film-export";
import { createHttp } from "./http";
import { ids } from "./fixtures";

const uuid = (n: number) => `c0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const shots = Array.from({ length: 60 }, (_, i) => ({ id: uuid(i + 1), title: `S${i + 1}`, duration: 10 }));
const coverage = film600Coverage({ kind: "agent", shots })!;
function assembly(): FilmTimelineInput {
  return { coverage: structuredClone(coverage), shots: structuredClone(shots), tracks: [{ id: uuid(100), kind: "video", name: "画面" }], clips: [], media: shots.map((shot, i) => ({ shotId: shot.id, takeId: uuid(200 + i), mimeType: "video/mp4", durationMs: 10000 })) };
}
function serverPlan() {
  return {
    scope: { userId: ids.char1, workspaceId: ids.char2 }, checkedAt: "2026-10-18T09:00:00Z",
    plan: { schemaVersion: 2, compilerVersion: "orafo-render-plan-v2", planDigest: "a".repeat(64), scope: { projectId: ids.project, branchId: ids.branch, workspaceId: ids.char2 }, executionProfile: { id: "ffmpeg-timeline-v2" },
      output: { mode: "final", width: 1920, height: 1080, frameCount: 15000, timebase: 1000, programDurationTick: 600000, outputDurationTick: 600000, videoCodec: "h264", container: "mp4" }, placeholders: [], captions: [],
      usages: shots.map((shot, i) => ({ usageId: uuid(300 + i), entityId: shot.id, program: { startTick: i * 10000, endTick: (i + 1) * 10000, timebase: 1000 } })),
      visuals: shots.map((_, i) => ({ usageId: uuid(300 + i), frameStart: i * 250, frameEndExclusive: (i + 1) * 250 })),
    },
  };
}
function transport(value: ReturnType<typeof serverPlan>) {
  const fetchImpl = vi.fn<typeof fetch>(async () => new Response(JSON.stringify(value), { status: 200, headers: { "Content-Type": "application/json" } }));
  return { http: createHttp({ fetchImpl, retryDelayMs: 0 }), fetchImpl };
}
const options = { projectId: ids.project, branchId: ids.branch, exportId: uuid(999), coverage };

describe("explicit new 600-second profile coverage", () => {
  it("accepts sixty complete 10s video sources and explicit 10s still usages without inventing source duration", () => {
    const input = assembly();
    const commands = filmAssemblyCommands(input)!;
    expect(commands).toHaveLength(60); expect(commands.every(command => command.payload.durationTick === 10000)).toBe(true);
    input.media![2] = { ...input.media![2], mimeType: "image/png", durationMs: undefined };
    expect(filmAssemblyCommands(input)).toHaveLength(60);
  });

  it("rejects a 9.8s third source before any clip writes rather than silently shortening or freezing it", () => {
    const input = assembly(); input.media![2].durationMs = 9800;
    expect(() => filmAssemblyCommands(input)).toThrow(/第3镜.*不足200毫秒/);
    expect(input.clips).toEqual([]); expect(input.media![2].durationMs).toBe(9800);
    input.media![2].durationMs = undefined;
    expect(() => filmAssemblyCommands(input)).toThrow(/第3镜.*时长.*不可核对/);
  });

  it("checks existing picture intervals and the actual used take/source-in/rate, not a newer entity adoption", () => {
    const input = assembly();
    input.clips = [{ id: uuid(400), entityId: shots[2].id, trackId: uuid(100), kind: "media", takeId: uuid(800), startTick: 20000, durationTick: 10000, sourceInTick: 500, playbackRate: { numerator: 2, denominator: 1 }, volume: 0 }];
    input.sources = { [uuid(800)]: { url: "/old-real-source.mp4", mimeType: "video/mp4", durationMs: 20000 } };
    expect(() => assertFilm600Assembly(coverage, input)).toThrow(/第3镜.*不足500毫秒/);
    input.sources[uuid(800)].durationMs = 20500;
    expect(() => assertFilm600Assembly(coverage, input)).not.toThrow();
    input.clips[0].durationTick = 9800;
    expect(() => filmAssemblyCommands(input)).toThrow(/第3镜.*时间线区间/);
  });

  it("preserves unprofiled manual short-film trimming behavior", () => {
    const input = assembly(); delete input.coverage; input.media![2].durationMs = 9800;
    const commands = filmAssemblyCommands(input)!;
    expect(commands.find(command => command.payload.entityId === shots[2].id)?.payload.durationTick).toBe(9800);
    expect(film600Coverage({ kind: "video", shots })).toBeUndefined();
    expect(film600Coverage({ kind: "agent", shots: shots.slice(0, 6) })).toBeUndefined();
  });

  it("freezes the validated profile alongside the actual Go plan, without adding it to the render POST", async () => {
    const { http, fetchImpl } = transport(serverPlan());
    const input = { ...options, coverage: structuredClone(coverage) };
    const prepared = await prepareFilmExport(input, http);
    expect(prepared.coverage).toEqual(coverage);
    input.coverage.shots[0].id = uuid(1234);
    expect(prepared.coverage?.shots[0].id).toBe(shots[0].id);
    expect(fetchImpl).toHaveBeenCalledOnce();
  });

  it("reports a short third usage even when a later shot still ends at 600 seconds", async () => {
    const response = serverPlan(); response.plan.usages[2].program.endTick -= 200; response.plan.visuals[2].frameEndExclusive -= 5;
    const { http, fetchImpl } = transport(response);
    await expect(prepareFilmExport(options, http)).rejects.toThrow(/第3镜.*不足200毫秒/);
    expect(fetchImpl.mock.calls.every(([, init]) => !init?.method || init.method === "GET")).toBe(true);
  });

  it("reports the final short shot and refuses a plausible 599.8s success", async () => {
    const response = serverPlan(); response.plan.usages[59].program.endTick = 599800; response.plan.visuals[59].frameEndExclusive = 14995;
    response.plan.output.programDurationTick = 599800; response.plan.output.outputDurationTick = 599800; response.plan.output.frameCount = 14995;
    const { http } = transport(response);
    await expect(prepareFilmExport(options, http)).rejects.toThrow(/第60镜.*不足200毫秒/);
  });

  it("cannot let another shot's overlay mask the third shot's missing coverage and rechecks before start", async () => {
    const response = serverPlan(); response.plan.usages[2].program.endTick -= 200; response.plan.visuals[2].frameEndExclusive -= 5;
    response.plan.usages.push({ usageId: uuid(700), entityId: shots[3].id, program: { startTick: 29800, endTick: 30000, timebase: 1000 } });
    response.plan.visuals.push({ usageId: uuid(700), frameStart: 745, frameEndExclusive: 750 });
    await expect(prepareFilmExport(options, transport(response).http)).rejects.toThrow(Film600CoverageError);
    const { http, fetchImpl } = transport(serverPlan());
    const prepared = await prepareFilmExport(options, http);
    prepared.plan.usages[2].program.endTick -= 200; prepared.plan.visuals[2].frameEndExclusive -= 5;
    await expect(startFilmExport(prepared, http)).rejects.toThrow(/第3镜/);
    expect(fetchImpl).toHaveBeenCalledOnce();
  });
});
