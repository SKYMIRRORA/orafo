export type EditShot = { id: string; prompt: string; kind?: string };

export const SMART_EDIT_MODES = [
  { id: "default", label: "默认模式", detail: "打开时间线，裁剪、拆分、字幕和成片校验都在那里。" },
  { id: "explain", label: "讲解视频", detail: "用已有镜头和字幕把要讲的话对上画面，不另造口播人。" },
  { id: "ads", label: "批量广告", detail: "把当前镜头的主体写进其余空镜，每条留下「开口：」自己填。" },
  { id: "talk", label: "口播视频", detail: "切到这一镜的台词，写出要对着镜头说的话。" },
  { id: "mix", label: "素材混剪", detail: "只用已经采用的画面重组，时间线里调整顺序。" },
] as const;

export type SmartEditMode = (typeof SMART_EDIT_MODES)[number]["id"];

export function batchAdOpenings(shots: EditShot[], sourceId: string) {
  const source = shots.find((shot) => shot.id === sourceId && shot.kind !== "poster");
  const base = source?.prompt.trim() ?? "";
  if (!base) return { shots, filled: 0, reason: "先在当前镜头写好主体" };
  let filled = 0;
  const next = shots.map((shot) => {
    if (shot.id === sourceId || shot.kind === "poster" || shot.prompt.trim()) return shot;
    filled += 1;
    return { ...shot, prompt: `${base}\n开口：` };
  });
  return { shots: next, filled, reason: filled ? "" : "没有空的镜头可以写入" };
}
