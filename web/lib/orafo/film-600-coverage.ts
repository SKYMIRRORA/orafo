export type Film600Coverage = {
  profile: "film-600s-v1"; durationTick: 600000;
  shots: { id: string; startTick: number; durationTick: 10000 }[];
};
type PlannedShot = { id: string; duration: number; kind?: string };
export class Film600CoverageError extends Error {
  readonly code = "film_600_coverage";
  constructor(readonly shotId: string | undefined, message: string) { super(message); this.name = "Film600CoverageError"; }
}
export function film600Coverage(project: { kind: string; shots: readonly PlannedShot[] }): Film600Coverage | undefined {
  const shots = project.shots.filter(shot => shot.kind !== "poster");
  if (project.kind !== "agent" || shots.length !== 60 || shots.some(shot => shot.duration !== 10)) return undefined;
  return { profile: "film-600s-v1", durationTick: 600000, shots: shots.map((shot, index) => ({ id: shot.id, startTick: index * 10000, durationTick: 10000 })) };
}
function validate(coverage: Film600Coverage) {
  if (coverage.profile !== "film-600s-v1" || coverage.durationTick !== 600000 || coverage.shots.length !== 60 || new Set(coverage.shots.map(shot => shot.id)).size !== 60 || coverage.shots.some((shot, index) => !shot.id || shot.startTick !== index * 10000 || shot.durationTick !== 10000)) throw new Film600CoverageError(undefined, "十分钟作品的原60镜范围不完整，未装配或导出。");
}
function problem(coverage: Film600Coverage, index: number, message: string): never {
  throw new Film600CoverageError(coverage.shots[index].id, `第${index + 1}镜${message}；十分钟作品每镜需完整10000毫秒，未缩短、补黑或延长冻结帧。`);
}
type Source = { mimeType: string; durationMs?: number };
type Clip = { entityId: string; trackId: string; kind: string; takeId?: string; startTick: number; durationTick: number; sourceInTick: number; playbackRate?: { numerator: number; denominator: number } };

/** Called only before writing the new 600s profile's assembly commands. An
 * unmade shot can still be represented by an explicit 10s placeholder; a real
 * but short source cannot silently replace it with a shorter media usage. */
export function assertFilm600Assembly(coverage: Film600Coverage | undefined, input: {
  shots: readonly PlannedShot[]; tracks: readonly { id: string; kind?: string; name?: string; order?: number }[];
  clips?: readonly Clip[]; media?: readonly (Source & { shotId: string; takeId: string })[];
  sources?: Record<string, Source>;
}) {
  if (!coverage) return;
  validate(coverage);
  const shots = input.shots.filter(shot => shot.kind !== "poster");
  if (shots.length !== 60 || shots.some((shot, index) => shot.id !== coverage.shots[index].id || shot.duration !== 10)) throw new Film600CoverageError(undefined, "十分钟作品镜头范围已改变，请重新核对计划。");
  const videoTracks = input.tracks.filter(track => track.kind === "video");
  const track = videoTracks.find(item => item.name === "画面") ?? [...videoTracks].sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.id.localeCompare(b.id))[0];
  if (!track) return; // Existing assembly reports a missing picture track.
  for (const [index, shot] of coverage.shots.entries()) {
    const existing = (input.clips ?? []).filter(clip => clip.trackId === track.id && clip.entityId === shot.id);
    if (existing.length > 1) problem(coverage, index, "有多个画面片段，需明确整理为本镜完整区间");
    const clip = existing[0];
    if (clip && (clip.startTick !== shot.startTick || clip.durationTick !== 10000)) problem(coverage, index, `时间线区间为${clip.startTick}–${clip.startTick + clip.durationTick}毫秒，与${shot.startTick}–${shot.startTick + 10000}毫秒不符`);
    const adopted = input.media?.find(media => media.shotId === shot.id && media.takeId);
    const takeId = clip?.kind === "media" ? clip.takeId : adopted?.takeId;
    if (!takeId) continue;
    const source = input.sources?.[takeId] ?? input.media?.find(media => media.takeId === takeId);
    if (!source) problem(coverage, index, "原件的类型或时长不可核对");
    if (source.mimeType.startsWith("image/")) continue; // An explicit still image is not a frozen short video.
    const rate = clip?.playbackRate ?? { numerator: 1, denominator: 1 };
    const start = clip?.sourceInTick ?? 0;
    if (!source.mimeType.startsWith("video/") || !Number.isSafeInteger(source.durationMs) || (source.durationMs ?? 0) <= 0 || !Number.isSafeInteger(start) || start < 0 || !Number.isSafeInteger(rate.numerator) || !Number.isSafeInteger(rate.denominator) || rate.numerator <= 0 || rate.denominator <= 0) problem(coverage, index, "视频原件时长或实际使用区间不可核对");
    const required = start + 10000 * rate.numerator / rate.denominator;
    if (required > source.durationMs!) problem(coverage, index, `视频原件只可用${source.durationMs}毫秒，本次来源区间需到${required}毫秒，不足${required - source.durationMs!}毫秒`);
  }
}

type Plan = {
  output: { programDurationTick: number; outputDurationTick: number; frameCount: number };
  usages: readonly { usageId: string; entityId: string; program: { startTick: number; endTick: number; timebase: number } }[];
  visuals: readonly { usageId: string; frameStart: number; frameEndExclusive: number }[];
};
/** Uses the actual server plan. It never constructs a plan, invents source
 * length, or repairs gaps by changing durations or adding frozen frames. */
export function assertFilm600Plan(coverage: Film600Coverage | undefined, plan: Plan) {
  if (!coverage) return;
  validate(coverage);
  if (!Array.isArray(plan.usages) || !Array.isArray(plan.visuals)) throw new Film600CoverageError(undefined, "服务端十分钟成片计划缺少真实片段依据。");
  const visual = new Map(plan.visuals.map(item => [item.usageId, item]));
  for (const [index, shot] of coverage.shots.entries()) {
    const intervals = plan.usages.filter(usage => usage.entityId === shot.id && visual.has(usage.usageId)).map(usage => ({ usage, frame: visual.get(usage.usageId)! })).sort((a, b) => a.usage.program.startTick - b.usage.program.startTick);
    let end = shot.startTick;
    for (const { usage, frame } of intervals) {
      const range = usage.program;
      if (range.timebase !== 1000 || !Number.isSafeInteger(range.startTick) || !Number.isSafeInteger(range.endTick) || range.startTick < shot.startTick || range.endTick > shot.startTick + 10000 || range.endTick <= range.startTick || frame.frameStart !== range.startTick / 40 || frame.frameEndExclusive !== range.endTick / 40) problem(coverage, index, "真实片段或帧范围与本镜计划不符");
      if (range.startTick > end) problem(coverage, index, `画面在${end}–${range.startTick}毫秒存在${range.startTick - end}毫秒缺口`);
      end = Math.max(end, range.endTick);
    }
    if (end !== shot.startTick + 10000) problem(coverage, index, `画面只覆盖${Math.max(0, end - shot.startTick)}毫秒，不足${shot.startTick + 10000 - end}毫秒`);
  }
  if (plan.output.programDurationTick !== 600000 || plan.output.outputDurationTick !== 600000 || plan.output.frameCount !== 15000) throw new Film600CoverageError(undefined, "实际成片时间线不是600000毫秒/15000帧，未按十分钟作品交付。");
}
