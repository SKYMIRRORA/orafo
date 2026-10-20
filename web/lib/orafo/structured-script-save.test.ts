import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { planCommands, planWarnings, type PlannedCommand } from "./diff";
import { OrafoApiError } from "./http";
import { ProjectSync } from "./sync";
import type { Snapshot } from "./types";
import type { Project } from "@/lib/studio";
import { readStructuredScriptState, structuredScriptSave } from "./structured-script-save";

const docId = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1";
const blockId = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2";
type StructuredSnapshot = Omit<Snapshot, "scripts"> & { scripts: { id: string; entityId: string; revision: number; document: { schemaVersion: number; blocks: { id: string; kind: string; text: string; contentRevision: number; lineage: string[] }[]; scenes: unknown[] } }[] };
function fixture(): StructuredSnapshot {
  const snap = snapshotFixture();
  const script = snap.entities.find((entity) => entity.id === ids.story)!;
  script.type = "script"; script.content = "第1集\n\n原文对白。";
  return { ...snap, scripts: [{ id: docId, entityId: ids.story, revision: 7, document: { schemaVersion: 1, blocks: [{ id: blockId, kind: "raw", text: String(script.content), contentRevision: 4, lineage: [] }], scenes: [] } }] };
}
function harness(mode?: "conflict" | "lost-after-save" | "head-conflict") {
  const snap = fixture();
  const sent: PlannedCommand[] = [];
  const errors: string[] = [];
  const shown: Project[] = [];
  let special = mode;
  const sync = new ProjectSync({
    initial: snapshotToProject(structuredClone(snap)),
    fetchSnapshot: async () => structuredClone(snap),
    onRemote: (project) => shown.push(project), onError: (message) => errors.push(message), debounceMs: 10000,
    transport: async (command) => {
      sent.push(command);
      if (special === "head-conflict" && command.type === "project.update") {
        special = undefined;
        snap.scripts[0].document.blocks[0].text = "其他作者已经更新正文";
        snap.scripts[0].revision++;
        snap.entities.find((entity) => entity.id === ids.story)!.content = "其他作者已经更新正文";
        throw new OrafoApiError(409, { code: "revision_conflict", message: "changed" });
      }
      if (command.type === "script.save") {
        const entity = snap.entities.find((value) => value.id === ids.story)!;
        const document = snap.scripts[0];
        if (special === "conflict") {
          special = undefined;
          document.document.blocks[0].text = "其他作者已经更新正文"; document.revision++; entity.content = "其他作者已经更新正文"; entity.revision++;
          throw new OrafoApiError(409, { code: "revision_conflict", message: "changed" });
        }
        if (command.expected[docId] !== document.revision || command.expected[ids.story] !== entity.revision) throw new OrafoApiError(409, { code: "revision_conflict", message: "CAS" });
        const block = (command.payload.blocks as { id: string; text: string }[])[0];
        expect(block.id).toBe(blockId);
        document.document.blocks[0].text = block.text; document.document.blocks[0].contentRevision++; document.revision++;
        entity.content = block.text; entity.revision++;
        if (special === "lost-after-save") { special = undefined; throw new OrafoApiError(0, { code: "network", message: "lost" }); }
        return { commandId: "saved", projectRevision: snap.project.revision, revisions: { [docId]: document.revision, [ids.story]: entity.revision } };
      }
      if (command.type === "entity.update") {
        expect(command.payload).not.toHaveProperty("content");
        const entity = snap.entities.find((value) => value.id === command.payload.id)!;
        if (command.expected[entity.id] !== entity.revision) throw new OrafoApiError(409, { code: "revision_conflict", message: "CAS" });
        entity.title = command.payload.title as string; entity.revision++;
        return { commandId: "title", projectRevision: snap.project.revision, revisions: { [entity.id]: entity.revision } };
      }
      return { commandId: "ignored", projectRevision: snap.project.revision, revisions: {} };
    },
  });
  return { sync, snap, sent, errors, shown };
}

describe("canonical structured episode editing", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());
  it("saves through script.save with unchanged block identity and fresh document/entity CAS", async () => {
    const h = harness();
    h.sync.update({ ...h.sync.project, script: { ...h.sync.project.script, title: "修改标题", prompt: "第1集\n\n修改后的对白。" } });
    await h.sync.flush();
    expect(h.sent.map((command) => command.type)).toEqual(["script.save", "entity.update"]);
    expect(h.sent[0].expected).toEqual({ [docId]: 7, [ids.story]: 2 });
    expect(h.sent[1].expected[ids.story]).toBe(3);
    expect(h.snap.scripts[0].document.blocks[0]).toMatchObject({ id: blockId, text: "第1集\n\n修改后的对白。", contentRevision: 5 });
    expect(h.sync.project.script.prompt).toBe("第1集\n\n修改后的对白。");
    expect(h.sync.index.entities[ids.story].structuredDocument?.revision).toBe(8);
    expect(h.errors).toEqual([]);
    expect(snapshotToProject(structuredClone(h.snap)).project.script.prompt).toBe("第1集\n\n修改后的对白。");
    h.sync.dispose();
  });
  it("loads the remote version after a concurrent script change instead of automatically overwriting it", async () => {
    const h = harness("conflict");
    h.sync.update({ ...h.sync.project, script: { ...h.sync.project.script, prompt: "我的新稿" } });
    await h.sync.flush();
    expect(h.sent.filter((command) => command.type === "script.save")).toHaveLength(1);
    expect(h.sync.project.script.prompt).toBe("其他作者已经更新正文");
    expect(h.errors.join()).toContain("分集正文已在别处更新");
    h.sync.dispose();
  });
  it("also refuses a body overwrite when a preceding project command caused a generic rebase", async () => {
    const h = harness("head-conflict");
    h.sync.update({ ...h.sync.project, title: "改标题", script: { ...h.sync.project.script, prompt: "我的新稿" } });
    await h.sync.flush();
    expect(h.sent.filter((command) => command.type === "script.save")).toHaveLength(0);
    expect(h.snap.scripts[0].document.blocks[0].text).toBe("其他作者已经更新正文");
    expect(h.errors.join()).toContain("分集正文已在别处更新");
    h.sync.dispose();
  });
  it("recognizes a committed save after its response was lost without another body write", async () => {
    const h = harness("lost-after-save");
    h.sync.update({ ...h.sync.project, script: { ...h.sync.project.script, prompt: "已保存但回执丢失的新稿" } });
    await h.sync.flush();
    await vi.advanceTimersByTimeAsync(2001);
    await h.sync.flush();
    expect(h.sent.filter((command) => command.type === "script.save")).toHaveLength(1);
    expect(h.sync.project.script.prompt).toBe("已保存但回执丢失的新稿");
    expect(h.snap.scripts[0].document.blocks[0].contentRevision).toBe(5);
    h.sync.dispose();
  });
  it("does not flatten a semantic multi-block screenplay through the plain text editor", () => {
    const snap = fixture();
    snap.scripts[0].document.blocks.push({ ...snap.scripts[0].document.blocks[0], id: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee3", kind: "dialogue", text: "语义对白" });
    const { project, index } = snapshotToProject(snap);
    const edit = { ...project, script: { ...project.script, prompt: "平铺改写" } };
    expect(planCommands(project, edit, index)).toEqual([]);
    expect(planWarnings(project, edit, index)[0]).toContain("结构化稿");
  });
  it("blocks stale canonical text and oversized edits before a command is made", () => {
    const state = readStructuredScriptState(fixture().scripts[0])!;
    expect(() => structuredScriptSave({ entityId: ids.story, entityRevision: 3, state, before: "不是当前正文", text: "新稿" })).toThrow("已在别处更新");
    expect(() => structuredScriptSave({ entityId: ids.story, entityRevision: 3, state, before: state.text, text: "中".repeat(100001) })).toThrow("100,000");
  });
});
