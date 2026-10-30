/** Compose/Look preview ratio stays local; project ratio only changes from settings 画幅. */
export function nextComposeRatio(projectRatio: string, localRatio?: string | null): string {
  const local = typeof localRatio === "string" ? localRatio.trim() : "";
  return local || projectRatio;
}

/** True when an onRatio handler would rewrite the whole project document (forbidden for preview/compose). */
export function ratioChangeRewritesProject(via: "settings" | "compose" | "preview"): boolean {
  return via === "settings";
}
