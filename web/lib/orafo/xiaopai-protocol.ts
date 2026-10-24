import { z } from "zod";
import type { Project, Shot, StoryCard } from "@/lib/studio";
import { posterLayoutProposalSchema, projectXiaopaiPosterLayoutSource, validateXiaopaiPosterLayoutProposal, type XiaopaiPosterLayoutSource } from "./poster-layout-contract";
export type { XiaopaiPosterLayoutLayer, XiaopaiPosterLayoutSource, XiaopaiPosterLayoutProposal } from "./poster-layout-contract";

export type XiaopaiPosterTextSource = { projectId: string; cardId: string; layerId: string; ratio: string | null; text: string; revision: string };

export type XiaopaiContext = {
  page: "home" | "projects" | "skills" | "editor" | "explore" | "skill";
  project?: Project;
  selectedId?: string;
  projects: { id: string; title: string }[];
  candidateIds?: Record<string, string[]>;
  runIds?: string[];
  referenceIds?: string[];
  capabilities?: {id:string;available:boolean}[];
  homeDraft?: string;
  posterEditor?: { projectId: string; cardId: string; revision: string; selection: XiaopaiPosterTextSource | null; layoutSource?: XiaopaiPosterLayoutSource };
};

const id = z.string().trim().min(1).max(120);
const draft = z.string().min(1).max(24_000).refine((value) => Boolean(value.trim()));
const stepSchema = z.discriminatedUnion("action", [
  z.object({ action: z.literal("navigate"), view: z.enum(["home", "projects", "skills", "settings"]) }).strict(),
  z.object({ action: z.literal("open_project"), projectId: id }).strict(),
  z.object({ action: z.literal("select_card"), cardId: id }).strict(),
  z.object({ action: z.literal("open_script") }).strict(),
  z.object({ action: z.literal("open_editor"), cardId: id }).strict(),
  z.object({ action: z.literal("open_progress") }).strict(),
  z.object({ action: z.literal("open_candidates"), cardId: id }).strict(),
  z.object({ action: z.literal("prepare_draft"), text: draft.refine(value=>value.length<=4000) }).strict(),
  z.object({ action: z.literal("prepare_script"), text: z.string().trim().min(1).max(4000) }).strict(),
  z.object({ action: z.literal("preview_candidate"), cardId: id, takeId: id }).strict(),
  z.object({ action: z.literal("cancel_run"), runId: id }).strict(),
  z.object({ action: z.literal("open_delete"), cardId: id }).strict(),
]);
const proposalSchema = z.union([
  z.object({ kind: z.literal("edit"), cardId: id, title: z.string().trim().min(1).max(120), prompt: draft }).strict(),
  z.object({ kind: z.literal("generate"), cardId: id, count: z.number().int().min(1).max(9) }).strict(),
  z.object({ kind: z.literal("poster_text"), cardId: id, layerId: id, text: z.string().max(4000).refine((value) => Boolean(value.trim())) }).strict(),
  posterLayoutProposalSchema,
]);
const replySchema = z.object({
  reply: z.string().trim().min(1).max(4000),
  steps: z.array(stepSchema).max(5),
  proposal: proposalSchema.nullable(),
  issues: z.array(z.string().trim().min(1).max(500)).max(20),
}).strict();

export type XiaopaiStep = z.infer<typeof stepSchema>;
export type XiaopaiProposal = z.infer<typeof proposalSchema>;
export type XiaopaiPosterTextProposal = Extract<XiaopaiProposal, { kind: "poster_text" }>;
export type XiaopaiReply = z.infer<typeof replySchema>;

export class XiaopaiProtocolError extends Error {
  constructor() { super("小拍返回的操作无法核对，页面没有改动，可以重新说明要做什么。"); this.name = "XiaopaiProtocolError"; }
}

type Card = StoryCard | Shot;
function cards(project?: Project): Card[] {
  return project ? [project.script, ...project.characters, ...project.scenes, ...project.shots] : [];
}

function candidates(context: XiaopaiContext, cardId: string): string[] {
  return context.candidateIds && Object.hasOwn(context.candidateIds, cardId) ? context.candidateIds[cardId] : [];
}

/** Validate the whole response before any registered page action is executed. */
export function parseXiaopaiReply(raw: string, context: XiaopaiContext): XiaopaiReply {
  try {
    if (typeof raw !== "string" || new TextEncoder().encode(raw).length > 128_000) throw new Error();
    const parsed = replySchema.parse(JSON.parse(raw));
    const cardIds = new Set(cards(context.project).map((card) => card.id));
    const scriptId = context.project?.script.id;
    const targetIds = new Set<string>();
    let preparations = 0;
    let outsideProject = false;
    let projectScoped = false;
    const openedProjects = new Set<string>();
    let leavesEditor = false;
    const assert = (valid: unknown) => { if (!valid) throw new Error(); };

    for (const step of parsed.steps) {
      if (step.action === "navigate") {
        if (step.view !== "settings") leavesEditor = true;
      } else if (step.action === "open_project") {
        assert(context.projects.some((project) => project.id === step.projectId));
        openedProjects.add(step.projectId);
        if (step.projectId !== context.project?.id) outsideProject = true;
      } else if (step.action === "prepare_draft") {
        preparations += 1;
        targetIds.add("home-draft");
      } else {
        assert(context.project);
        projectScoped = true;
        if ("cardId" in step) {
          assert(cardIds.has(step.cardId));
          targetIds.add(step.cardId);
          if (["open_editor", "open_candidates", "preview_candidate"].includes(step.action)) assert(step.cardId !== scriptId);
          if (step.action === "preview_candidate") assert(candidates(context, step.cardId).includes(step.takeId));
        }
        if (step.action === "open_script" || step.action === "prepare_script") {
          assert(scriptId && cardIds.has(scriptId));
          targetIds.add(scriptId!);
        }
        if (step.action === "prepare_script") preparations += 1;
        if (step.action === "cancel_run") {
          assert(context.runIds?.includes(step.runId));
          preparations += 1;
          targetIds.add(`run:${step.runId}`);
        }
        if (step.action === "open_delete") preparations += 1;
      }
      // Clarifying replies can still show a known object or open a real entry.
      if (parsed.issues.length) assert(!["prepare_draft", "prepare_script", "cancel_run", "open_delete"].includes(step.action));
    }
    if (parsed.proposal) {
      assert(context.project && !parsed.issues.length);
      assert(cardIds.has(parsed.proposal.cardId) && parsed.proposal.cardId !== scriptId);
      targetIds.add(parsed.proposal.cardId);
      preparations += 1;
      assert(!leavesEditor);
      if (parsed.proposal.kind === "poster_text" || parsed.proposal.kind === "poster_layout") {
        const editor = context.posterEditor;
        const poster = context.project?.shots.find((card) => card.id === parsed.proposal!.cardId);
        assert(context.page === "editor" && poster?.kind === "poster");
        assert(editor && context.selectedId === parsed.proposal.cardId);
        assert(editor!.projectId === context.project!.id && editor!.cardId === parsed.proposal.cardId);
        assert(typeof editor!.revision === "string" && Boolean(editor!.revision.trim()));
        const source = parsed.proposal.kind === "poster_text" ? editor!.selection : editor!.layoutSource;
        assert(source && source.projectId === editor!.projectId && source.cardId === editor!.cardId && source.revision === editor!.revision);
        assert(source!.ratio === null || typeof source!.ratio === "string" && Boolean(source!.ratio.trim()));
        if (parsed.proposal.kind === "poster_text") {
          assert(editor!.selection!.layerId === parsed.proposal.layerId && typeof editor!.selection!.text === "string");
        } else {
          const layoutSource = editor!.layoutSource!;
          assert(layoutSource.selectedLayerId === null || typeof layoutSource.selectedLayerId === "string" && Boolean(layoutSource.selectedLayerId.trim()));
          assert(!editor!.selection || editor!.selection.ratio === layoutSource.ratio);
          validateXiaopaiPosterLayoutProposal(parsed.proposal, layoutSource);
        }
        assert(parsed.steps.every((step) => step.action === "select_card" && step.cardId === parsed.proposal!.cardId));
      } else {
        // A local poster draft is a different write surface from its saved
        // card description and media controls; never silently change channels.
        assert(context.posterEditor === undefined);
      }
    }
    assert(preparations <= 1);
    // No write, draft preparation, or local-object access may be mixed with
    // switching to another project's scope. A fresh request follows that switch.
    assert(!outsideProject || (!projectScoped && !targetIds.size && !preparations));
    assert(openedProjects.size <= 1);
    assert(targetIds.size <= 1);
    return parsed;
  } catch {
    throw new XiaopaiProtocolError();
  }
}

/** Only semantic source material participates; chat, geometry and UI do not. */
export function xiaopaiFingerprint(context: XiaopaiContext): string {
  const project = context.project;
  const card = cards(project).find((entry) => entry.id === context.selectedId);
  const shot = project?.shots.find((entry) => entry.id === context.selectedId);
  const linked = shot ? [shot] : project?.shots.filter((entry) => entry.characters?.includes(context.selectedId ?? "") || entry.scenes?.includes(context.selectedId ?? "")) ?? [];
  const characterIds = new Set(linked.flatMap((entry) => entry.characters ?? []));
  const sceneIds = new Set(linked.flatMap((entry) => entry.scenes ?? []));
  const brief = (entry: Card) => ({ id: entry.id, title: entry.title, prompt: entry.prompt, image: entry.image, takeId: entry.takeId ?? null });
  const candidateIds = Object.fromEntries(Object.entries(context.candidateIds ?? {}).filter(([cardId]) => cards(project).some((entry) => entry.id === cardId)).sort(([a], [b]) => a.localeCompare(b)).map(([cardId, ids]) => [cardId, [...ids].sort()]));
  return JSON.stringify({
    projectId: project?.id ?? null,
    selectedId: context.selectedId ?? null,
    selected: card ? { ...brief(card), ...(shot ? { duration: shot.duration, movement: shot.movement, characters: shot.characters ?? [], scenes: shot.scenes ?? [], ...(shot.propReferenceBasis === undefined ? {} : { propReferenceBasis: shot.propReferenceBasis }) } : {}) } : null,
    canon: project ? {
      style: project.style, ratio: project.ratio, idea: project.prompt,
      script: { id: project.script.id, title: project.script.title, ...(card?.id === project.script.id ? {} : { prompt: project.script.prompt }), mode: project.script.scriptStudio?.mode ?? "general" },
      characters: project.characters.filter((entry) => card?.id === project.script.id || characterIds.has(entry.id)).map(brief),
      scenes: project.scenes.filter((entry) => card?.id === project.script.id || sceneIds.has(entry.id)).map(brief),
    } : null,
    candidateIds,
    runIds: [...(context.runIds ?? [])].sort(),
    referenceIds: [...(context.referenceIds ?? [])].sort(),
    // Explicit projection keeps arbitrary local editor/layout data out of the
    // fingerprint and provider material. Preserve text whitespace verbatim.
    posterEditor: context.posterEditor ? {
      projectId: context.posterEditor.projectId, cardId: context.posterEditor.cardId, revision: context.posterEditor.revision,
      selection: context.posterEditor.selection ? {
        projectId: context.posterEditor.selection.projectId, cardId: context.posterEditor.selection.cardId,
        layerId: context.posterEditor.selection.layerId, ratio: context.posterEditor.selection.ratio,
        text: context.posterEditor.selection.text, revision: context.posterEditor.selection.revision,
      } : null,
      ...(context.posterEditor.layoutSource ? { layoutSource: projectXiaopaiPosterLayoutSource(context.posterEditor.layoutSource) } : {}),
    } : null,
  });
}

const fixed = (reply: string, steps: XiaopaiStep[] = [], issues: string[] = []): XiaopaiReply => ({ reply, steps, proposal: null, issues });
const missingProject = () => fixed("先打开一个项目，再定位项目里的内容。", [], ["请先打开一个项目。"]);

/** Deliberately small exact vocabulary; arbitrary language uses the planner. */
export function resolveXiaopaiCommand(text: string, context: XiaopaiContext): XiaopaiReply | null {
  const command = text.trim().replace(/[。！!]$/, "");
  const views: Record<string, "home" | "projects" | "skills" | "settings"> = {
    首页: "home", 打开首页: "home", 回到首页: "home", 项目: "projects", 打开项目: "projects", 项目列表: "projects", 打开项目列表: "projects",
    技能: "skills", 技能库: "skills", 打开技能: "skills", 打开技能库: "skills", 设置: "settings", 打开设置: "settings", 模型设置: "settings", 打开模型设置: "settings",
  };
  if (Object.hasOwn(views, command)) return fixed("打开对应入口。", [{ action: "navigate", view: views[command] }]);
  if (["打开剧本", "查看剧本"].includes(command)) return context.project ? fixed("打开当前项目的剧本。", [{ action: "open_script" }]) : missingProject();
  if (["定位当前卡", "定位当前节点"].includes(command)) return context.project && context.selectedId && cards(context.project).some(card=>card.id===context.selectedId) ? fixed("定位当前卡。", [{action:"select_card",cardId:context.selectedId}]) : missingProject();
  if (["制作进度", "打开进度", "打开制作进度", "查看进度"].includes(command)) return context.project ? fixed("打开当前项目的制作进度。", [{ action: "open_progress" }]) : missingProject();
  if (["看看候选", "查看候选", "打开候选"].includes(command)) {
    if (!context.project) return missingProject();
    if (!context.selectedId || context.selectedId === context.project.script.id || !cards(context.project).some((card) => card.id === context.selectedId)) return fixed("先选择要查看候选的角色、场景、分镜或图文卡。", [], ["尚未选中可查看候选的卡片。"]);
    return fixed("打开这张卡的候选。", [{ action: "open_candidates", cardId: context.selectedId }]);
  }
  const ordinal = /^(?:打开|定位|看看)?第([1-9]\d?|[一二三四五六七八九十两]{1,3})(?:镜|个镜头|个分镜)$/.exec(command);
  if (ordinal) {
    if (!context.project) return missingProject();
    const values: Record<string, number> = { 一: 1, 二: 2, 两: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9 };
    const label = ordinal[1];
    const number = /^\d+$/.test(label) ? Number(label) : label === "十" ? 10 : /^[一二三四五六七八九]?十[一二三四五六七八九]?$/.test(label) ? (values[label.split("十")[0]] ?? 1) * 10 + (values[label.split("十")[1]] ?? 0) : values[label];
    const shot = context.project.shots.filter((entry) => entry.kind !== "poster")[number - 1];
    if (!shot) return fixed("当前项目里没有这个序号的分镜。", [], ["请按当前分镜顺序选择一个存在的序号。"]);
    return fixed(`定位第 ${number} 镜「${shot.title}」。`, [{ action: "select_card", cardId: shot.id }]);
  }
  if (command.startsWith("打开")) {
    const title = command.slice(2).replace(/^[“「"]|[”」"]$/g, "");
    const matches = context.projects.filter((project) => project.title === title);
    if (matches.length > 1) return fixed("项目名称重复，请从项目列表选择要打开的项目。", [{ action: "navigate", view: "projects" }], ["有多个同名项目。"]);
    if (matches.length === 1) return fixed(`打开项目「${matches[0].title}」。`, [{ action: "open_project", projectId: matches[0].id }]);
  }
  return null;
}
