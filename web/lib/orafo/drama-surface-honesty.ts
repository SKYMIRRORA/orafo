/** Surface honesty for unfinished drama controls — no deep WIP merge. */

/** Classic first-batch whitelist (must stay aligned with dramaPlanTaskTypes). */
export const DRAMA_CLASSIC_FIRST_BATCH = [
  "episode.revise",
  "episode.draft",
  "script.audit",
  "script.recheck",
  "shot.plan",
  "shot.revise",
] as const;

export type DramaClassicFirstBatch = (typeof DRAMA_CLASSIC_FIRST_BATCH)[number];

export const DRAMA_SURFACE_SCOPE_NOTE =
  "当前计划可选工作类型仅含经典首批 6 项（分集起草/修订、剧本审核/复核、分镜规划/修订）。制片/选题/素材抽取等其余任务仍为 first_batch_not_implemented，表面不提供假入口；详见 docs/ops/drama-first-batch-remaining-stubs.md。";

export const DRAMA_STUBS_HANDOFF = "docs/ops/drama-first-batch-remaining-stubs.md";

export function isDramaClassicFirstBatch(taskType: string): boolean {
  return (DRAMA_CLASSIC_FIRST_BATCH as readonly string[]).includes(taskType);
}

export function dramaSurfaceScopeNote(): string {
  return DRAMA_SURFACE_SCOPE_NOTE;
}
