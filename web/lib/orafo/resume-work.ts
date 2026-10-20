import type { Candidate } from "./mapping";
import { ACTIVE, PROBLEMS } from "./production";
import type { RunRow } from "./runtime";

export type ResumeLabel = "生成中" | "失败" | "待选";

export type ResumeSource = {
  id: string;
  runs: readonly RunRow[];
  candidates: readonly Candidate[];
  cards?: readonly string[];
  dismissed?: readonly string[];
  seen?: Readonly<Record<string, number>>;
};

const rank: Record<ResumeLabel, number> = { 生成中: 0, 失败: 1, 待选: 2 };

function listed(id: string | undefined, cards: ReadonlySet<string> | null) {
  return !!id && (cards === null || cards.has(id));
}

export function resumeLabel(source: Omit<ResumeSource, "id">): ResumeLabel | null {
  const cards = source.cards ? new Set(source.cards) : null;
  const dismissed = new Set(source.dismissed ?? []);
  const seen = source.seen ?? {};
  const runs = source.runs.filter((run) => run.modality === "image" && listed(run.scope?.objectIds?.[0], cards));
  if (runs.some((run) => ACTIVE.includes(run.state))) return "生成中";
  if (runs.some((run) => PROBLEMS.includes(run.state) && !dismissed.has(run.id))) return "失败";
  const waiting = source.candidates.some((candidate) => {
    const seenAt = seen[candidate.entityId];
    return listed(candidate.entityId, cards) && !candidate.selected && candidate.createdAt > (typeof seenAt === "number" ? seenAt : 0);
  });
  return waiting ? "待选" : null;
}

export function resumeWork(sources: readonly ResumeSource[]): { id: string; label: ResumeLabel }[] {
  const labeled: { id: string; label: ResumeLabel }[] = [];
  for (const source of sources) {
    const label = resumeLabel(source);
    if (label) labeled.push({ id: source.id, label });
  }
  return labeled.sort((a, b) => rank[a.label] - rank[b.label]);
}

export function resumeMarks(projectId: string, storage: Pick<Storage, "getItem">): { dismissed: string[]; seen: Record<string, number> } {
  const read = (kind: "dismissed" | "seen"): unknown => {
    try {
      return JSON.parse(storage.getItem(`orafo:${kind}:${projectId}`) ?? "null");
    } catch {
      return null;
    }
  };
  const dismissed = read("dismissed");
  const seen = read("seen");
  const seenAt: Record<string, number> = {};
  if (seen && typeof seen === "object" && !Array.isArray(seen)) {
    for (const [id, value] of Object.entries(seen)) if (typeof value === "number") seenAt[id] = value;
  }
  return { dismissed: Array.isArray(dismissed) ? dismissed.filter((id): id is string => typeof id === "string") : [], seen: seenAt };
}
