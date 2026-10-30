import type { Project } from "@/lib/studio";
import { displayTitle, linkedShotCount } from "@/lib/studio";
import type { Candidate } from "./mapping";
import type { WorkspaceAsset } from "./workspace-assets";

export type ShortcutItem = { id: string; label: string; chords: string[][] };

const modalSelector = '[data-slot="dialog-overlay"][data-state="open"],[data-slot="alert-dialog-overlay"][data-state="open"],[data-slot="sheet-overlay"][data-state="open"],[data-slot="drawer-overlay"][data-state="open"],[role="dialog"][aria-modal="true"]:not([data-state="closed"]),[role="alertdialog"][aria-modal="true"]:not([data-state="closed"]),dialog[open]';

/** Remember modal ownership before Radix's document handler can dismiss it. */
export function createCanvasShortcutGuard(root: Pick<Document, "querySelector">) {
  const owned = new WeakSet<Event>();
  const modalOwns = (event: Event) => {
    const target = event.target as Element | null;
    return event.defaultPrevented || !!target?.closest?.('[role="dialog"],[role="alertdialog"],dialog[open]') || !!root.querySelector(modalSelector);
  };
  return {
    capture(event: Event) { if (modalOwns(event)) owned.add(event); },
    blocked(event: Event) { return owned.has(event) || modalOwns(event); },
  };
}

/** Keys the workflow canvas actually handles. Grouping is omitted: nodes are not groups. */
export const canvasShortcutGroups: { title: string; items: ShortcutItem[] }[] = [
  {
    title: "创作",
    items: [
      { id: "shot", label: "新镜头", chords: [["N"]] },
      { id: "place", label: "新建节点", chords: [["双击空白"], ["右键空白"]] },
      { id: "duplicate", label: "复制节点", chords: [["Ctrl", "D"]] },
      { id: "copy", label: "复制到剪贴板", chords: [["Ctrl", "C"]] },
      { id: "paste", label: "粘贴节点", chords: [["Ctrl", "V"]] },
      { id: "generate", label: "生成选中", chords: [["G"]] },
      { id: "skill", label: "调用技能", chords: [["/"]] },
      { id: "send", label: "发送 / 生成", chords: [["Ctrl", "Enter"]] },
      { id: "neighbor", label: "上一镜 / 下一镜", chords: [["["], ["]"]] },
      { id: "select-all", label: "全选", chords: [["Ctrl", "A"]] },
    ],
  },
  {
    title: "缩放",
    items: [
      { id: "zoom-in", label: "放大", chords: [["Ctrl", "+"]] },
      { id: "zoom-out", label: "缩小", chords: [["Ctrl", "−"]] },
      { id: "fit", label: "适应画布", chords: [["F"], ["Ctrl", "0"]] },
      { id: "pinch", label: "触控板", chords: [["捏合"]] },
      { id: "wheel-zoom", label: "鼠标", chords: [["Ctrl", "滚轮"]] },
    ],
  },
  {
    title: "移动画布",
    items: [
      { id: "space", label: "拖动画布", chords: [["空格", "拖动"]] },
      { id: "select", label: "选择", chords: [["V"]] },
      { id: "hand", label: "抓手", chords: [["H"]] },
      { id: "trackpad-pan", label: "触控板", chords: [["双指滑动"]] },
      { id: "wheel-pan", label: "鼠标", chords: [["滚轮"]] },
      { id: "nudge", label: "移动节点", chords: [["方向键"]] },
      { id: "nudge-big", label: "大步移动节点", chords: [["Shift", "方向键"]] },
      { id: "constrain", label: "只沿一个方向拖动", chords: [["Shift", "拖动"]] },
    ],
  },
  {
    title: "其他",
    items: [
      { id: "undo", label: "撤销", chords: [["Ctrl", "Z"]] },
      { id: "redo", label: "重做", chords: [["Ctrl", "Shift", "Z"], ["Ctrl", "Y"]] },
      { id: "search", label: "画布节点搜索", chords: [["Ctrl", "F"]] },
      { id: "delete", label: "删除", chords: [["Delete"], ["⌫"]] },
      { id: "deselect", label: "取消选择", chords: [["Escape"], ["点空白"]] },
      { id: "save", label: "保存", chords: [["Ctrl", "S"]] },
      { id: "help", label: "快捷键", chords: [["?"]] },
    ],
  },
];

export type HistoryMedia = "all" | "image" | "video" | "audio";
export type HistoryOrder = "desc" | "asc";
export function canvasShortcutBoundaryNote(): string {
  return "画布节点不成组；列表只含当前画布真正响应的键。";
}

export function characterLookBoundaryNote(): string {
  return "角色造型只属于当前项目；没有跨项目角色历史，官方角色库尚未开放。";
}

export type HistoryGroup = { date: string; items: WorkspaceAsset[] };

const historyMedia = new Set<WorkspaceAsset["media"]>(["image", "video", "audio"]);

export function historyDay(time?: number) {
  if (typeof time !== "number" || !Number.isFinite(time) || time <= 0) return "";
  const date = new Date(time);
  const month = `${date.getMonth() + 1}`.padStart(2, "0");
  const day = `${date.getDate()}`.padStart(2, "0");
  return `${date.getFullYear()}-${month}-${day}`;
}

export function generationHistoryItems(assets: WorkspaceAsset[]) {
  return assets.filter((asset) => historyMedia.has(asset.media) && asset.url.trim());
}

export function generationHistoryCounts(assets: WorkspaceAsset[]) {
  const items = generationHistoryItems(assets);
  return {
    all: items.length,
    image: items.filter((asset) => asset.media === "image").length,
    video: items.filter((asset) => asset.media === "video").length,
    audio: items.filter((asset) => asset.media === "audio").length,
  };
}

export function generationHistoryGroups(assets: WorkspaceAsset[], media: HistoryMedia, order: HistoryOrder): HistoryGroup[] {
  const items = generationHistoryItems(assets).filter((asset) => media === "all" || asset.media === media);
  const dated = new Map<string, WorkspaceAsset[]>();
  const unknown: WorkspaceAsset[] = [];
  for (const asset of items) {
    const key = historyDay(asset.createdAt);
    if (!key) unknown.push(asset);
    else {
      const list = dated.get(key);
      if (list) list.push(asset);
      else dated.set(key, [asset]);
    }
  }
  const byTime = (a: WorkspaceAsset, b: WorkspaceAsset) => {
    const delta = (a.createdAt ?? 0) - (b.createdAt ?? 0);
    if (delta === 0) return a.title.localeCompare(b.title, "zh");
    return order === "asc" ? delta : -delta;
  };
  const groups = [...dated.entries()]
    .sort((a, b) => (order === "asc" ? a[0].localeCompare(b[0]) : b[0].localeCompare(a[0])))
    .map(([date, rows]) => ({ date, items: [...rows].sort(byTime) }));
  if (unknown.length) groups.push({ date: "时间未知", items: [...unknown].sort((a, b) => a.title.localeCompare(b.title, "zh")) });
  return groups;
}

export type CharacterLook = {
  id: string;
  title: string;
  prompt: string;
  url: string;
  takes: number;
  linkedShots: number;
};

export function characterLooks(project: Project, candidates: Record<string, Candidate[]>): CharacterLook[] {
  return project.characters.map((card) => {
    const takes = (candidates[card.id] ?? []).filter((candidate) => candidate.entityId === card.id && candidate.url.trim());
    const adopted = takes.find((candidate) => candidate.selected || candidate.takeId === card.takeId);
    const image = card.image.trim();
    return {
      id: card.id,
      title: displayTitle(card.title) || "未命名人物",
      prompt: card.prompt.trim(),
      url: adopted?.url || image || takes[0]?.url || "",
      takes: takes.length,
      linkedShots: linkedShotCount(project, card.id),
    };
  });
}

export function filterCharacterLooks(looks: CharacterLook[], query: string) {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return looks;
  return looks.filter((look) => `${look.title}\n${look.prompt}`.toLocaleLowerCase().includes(needle));
}
