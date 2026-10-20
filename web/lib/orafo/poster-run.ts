import type { Project } from "@/lib/studio";
import { posterPageOrder } from "./poster-export";
import { POSTER_PLAN_REJECT, parsePosterPlan, type PosterCount, type PosterPlan } from "./poster";
import { createTextRun, getCapabilities, getRun, TERMINAL_STATES, type Capability, type RunRow } from "./runtime";

export const POSTER_TEXT_UNAVAILABLE = "文本方案还没有配置，可以自己写画面描述";

const ASSET_REF = /^asset:([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
const POSTER_WAIT_MS = 60_000;

// The finished draft is on the run returned by GET /runtime/runs/{id}:
// result.text (gateway.Result.Text, kept by publicProviderResult). The worker
// also copies that draft into a file and stores take:<id> in result.artifactRefs.
// asset:<id> is the other sink shape; those bytes are the file at /assets/{id}/file.
export function posterPrompt(brief: string, count: PosterCount, style: string, ratio: string): string {
  return [
    `[[poster-plan:${count}]]`,
    `请按下面的想法，为图文写 ${count} 张页面方案。`,
    `风格：${style}。画幅：${ratio}。`,
    `想法：${brief}`,
    "只返回 JSON，不要解释，不要用 Markdown。",
    '形状：{"title":"","points":[""],"pages":[{"role":"cover","title":"","prompt":"","caption":""}]}',
    "pages 的长度必须等于张数。第一页 role 是 cover，其余是 page。每一页的 prompt 必填。张数大于 1 时 title 和 points 不能空。",
  ].join("\n");
}

function posterCountOf(project: Project): PosterCount | null {
  const count = project.shots.filter((shot) => shot.kind === "poster").length;
  return count === 1 || count === 4 || count === 6 || count === 9 ? count : null;
}

function posterCards(project: Project) {
  return posterPageOrder(project.shots.filter((shot) => shot.kind === "poster"));
}

export function applyPosterPlan(project: Project, plan: PosterPlan): { project: Project; skipped: string[] } {
  const skipped: string[] = [];
  const prompts = new Map<string, string>();
  posterCards(project).forEach((card, index) => {
      const page = plan.pages[index];
      const adopted = card.image.trim() !== "" || !!card.takeId;
      if (!page || card.prompt !== "" || adopted) {
        skipped.push(card.id);
        return;
      }
      prompts.set(card.id, page.prompt);
    });
  return {
    skipped,
    project: {
      ...project,
      shots: project.shots.map((shot) => (prompts.has(shot.id) ? { ...shot, prompt: prompts.get(shot.id) ?? shot.prompt } : shot)),
    },
  };
}

export async function readAssetText(assetId: string): Promise<string> {
  const response = await fetch(`/api/v1/assets/${encodeURIComponent(assetId)}/file`, { credentials: "same-origin" });
  if (!response.ok) throw new Error(POSTER_PLAN_REJECT);
  return response.text();
}

async function readPosterText(result: RunRow["result"], readAsset: (assetId: string) => Promise<string>): Promise<string> {
  for (const ref of result?.artifactRefs ?? []) {
    const assetId = ASSET_REF.exec(ref)?.[1];
    if (!assetId) continue;
    let body = "";
    try {
      body = (await readAsset(assetId)).trim();
    } catch (error) {
      if (error instanceof Error && error.message === POSTER_PLAN_REJECT) throw error;
      throw new Error(POSTER_PLAN_REJECT);
    }
    if (!body) throw new Error(POSTER_PLAN_REJECT);
    return body;
  }
  const text = typeof result?.text === "string" ? result.text.trim() : "";
  if (!text) throw new Error(POSTER_PLAN_REJECT);
  return text;
}

export type PosterFillInput = {
  project: Project;
  branchId: string;
  latest?: () => Project;
  capabilities?: Capability[];
  loadCapabilities?: () => Promise<Capability[]>;
  createRun?: (input: { id: string; projectId: string; branchId: string; goal: string }) => Promise<RunRow>;
  getRun?: (id: string) => Promise<RunRow>;
  readAsset?: (assetId: string) => Promise<string>;
  sleep?: (ms: number) => Promise<void>;
  clock?: () => number;
};

export async function fillPosterPlan(input: PosterFillInput): Promise<{ project: Project; skipped: string[]; notice: string | null; wrote: boolean }> {
  const same = { project: input.project, skipped: [] as string[], notice: null as string | null, wrote: false };
  const count = posterCountOf(input.project);
  if (count === null || count === 1) return same;
  try {
    const capabilities = input.capabilities ?? (await (input.loadCapabilities ?? getCapabilities)());
    if (!capabilities.some((capability) => capability.id === "text.generate" && capability.available)) {
      return { ...same, notice: POSTER_TEXT_UNAVAILABLE };
    }
    const created = await (input.createRun ?? createTextRun)({
      id: crypto.randomUUID(),
      projectId: input.project.id,
      branchId: input.branchId,
      goal: posterPrompt(input.project.prompt, count, input.project.style, input.project.ratio),
    });
    const finished = await waitForRun(created, input);
    if (finished.state !== "succeeded") throw new Error(POSTER_PLAN_REJECT);
    const raw = await readPosterText(finished.result, input.readAsset ?? readAssetText);
    const plan = parsePosterPlan(raw, count);
    const base = input.latest?.() ?? input.project;
    const applied = applyPosterPlan(base, plan);
    const wrote = applied.project.shots.some((shot, index) => shot.prompt !== base.shots[index]?.prompt);
    return { ...applied, notice: null, wrote };
  } catch {
    return { project: input.project, skipped: [], notice: POSTER_PLAN_REJECT, wrote: false };
  }
}

async function waitForRun(initial: RunRow, input: PosterFillInput): Promise<RunRow> {
  const read = input.getRun ?? getRun;
  const sleep = input.sleep ?? ((ms: number) => new Promise((resolve) => setTimeout(resolve, ms)));
  const clock = input.clock ?? Date.now;
  const started = clock();
  let current = initial;
  while (!TERMINAL_STATES.includes(current.state)) {
    if (clock() - started >= POSTER_WAIT_MS) throw new Error(POSTER_PLAN_REJECT);
    await sleep(400);
    current = await read(current.id);
  }
  return current;
}
