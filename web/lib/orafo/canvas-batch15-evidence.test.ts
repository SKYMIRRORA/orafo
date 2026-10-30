import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(__dirname, "../..");
const read = (...parts: string[]) => readFileSync(join(root, ...parts), "utf8");

describe("Batch15 P2 evidence pointers (source scan)", () => {
  it("D4-07 classification panel only claims 已交给 when onGenerate accepts", () => {
    const src = read("components/canvas/script-classification-panel.tsx");
    expect(src).toContain("accepted === false");
    expect(src).toContain("没有发出：当前不能生成");
    expect(src).toContain("已交给剧本编导");
    expect(src).toMatch(/const accepted = onGenerate\(/);
  });

  it("D4-08 chooseCandidate opens read without changeTaskType", () => {
    const src = read("components/canvas/drama-rework-panel.tsx");
    const start = src.indexOf("async function chooseCandidate");
    const end = src.indexOf("async function choosePurgedCandidate", start);
    expect(start).toBeGreaterThan(-1);
    expect(end).toBeGreaterThan(start);
    const body = src.slice(start, end);
    expect(body).toContain("setRead(next)");
    expect(body).not.toContain("changeTaskType");
  });

  it("B-08 writeProjectMeta flushes before success toast (rename/favorite)", () => {
    const src = read("app/page.tsx");
    expect(src).toMatch(/await store\.flush\(next\.id\);toast\.success\(ok\)/);
    expect(src).toContain("void writeProjectMeta(p,{...p,favorite:!p.favorite}");
    expect(src).toContain("void writeProjectMeta(target,next,'项目已重命名')");
  });

  it("D3-07 film production kind switch clears pending and confirm flags", () => {
    const src = read("components/canvas/film-production.tsx");
    expect(src).toMatch(/setKind\(value\); setSelectedIds\(\[\]\); setPending\(null\); setConfirmPlanRebuild\(false\)/);
  });

  it("D1-08 workbench image paste routes to addReferenceFile", () => {
    const src = read("components/workbench.tsx");
    expect(src).toContain("addReferenceFileRef.current(item.getAsFile()");
    expect(src).toContain("addReferenceFileRef.current = addReferenceFile");
  });

  it("D2-07 NodeVideoPreview toggles play/pause on the video element", () => {
    const src = read("components/canvas/canvas-node.tsx");
    expect(src).toContain("function NodeVideoPreview");
    expect(src).toMatch(/void video\.play\(\)/);
    expect(src).toMatch(/video\.pause\(\)/);
  });

  it("D4-09 drama task plan edits clear lastValidated", () => {
    const src = read("components/canvas/drama-task-plan.tsx");
    expect(src).toContain("lastValidated:undefined");
    expect(src).toMatch(/function change\(next:DramaTaskPlanDraft\)/);
  });

  it("D3-09 compose ratio helpers isolate local compose from project rewrite", () => {
    const src = read("lib/orafo/compose-ratio.ts");
    expect(src).toContain('via: "settings" | "compose" | "preview"');
    expect(src).toMatch(/return via === "settings"/);
  });
});
