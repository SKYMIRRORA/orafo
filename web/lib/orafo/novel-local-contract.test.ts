import { afterEach, describe, expect, it, vi } from "vitest";
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { api, createHttp } from "./http";
import { DEFAULT_NOVEL_SETTINGS } from "./novel-adaptation";
import { ensureNovelEpisodeProject } from "./novel-episode-handoff";
import { readNovelEpisodeDocument, resolveNovelEpisodeDocument, writeNovelEpisodeDocument, type EpisodeDocRef } from "./novel-episode-document";
import { loadNovelRecords, novelStoreHash, saveNovelRecord, type NovelScope } from "./novel-store";
import type { ProjectRow, Session, Snapshot } from "./types";

const enabled = process.env.NOVEL_LOCAL_CONTRACT === "1";
const root = fileURLToPath(new URL("../../../", import.meta.url));
const directory = path.join(root, ".local", "novel-local-contract-20261020");
const journalPath = path.join(directory, "journal.json");
const resultPath = path.join(directory, "result.json");
const base = "http://127.0.0.1:8790/api/v1";
const origin = "http://127.0.0.1:5174";
type Journal = { operationId: string; actorId: string; workspaceId: string; projectId?: string; branchId?: string; completed?: boolean; childProjectId?: string; childScriptId?: string; finalRef?: EpisodeDocRef; creates: { operationId: string; actorId: string; workspaceId: string; name: string; kind: string; description: string }[] };
async function durable(file: string, value: unknown) {
  await fs.mkdir(directory, { recursive: true });
  const handle = await fs.open(file, "w");
  try { await handle.writeFile(JSON.stringify(value, null, 2), "utf8"); await handle.sync(); } finally { await handle.close(); }
}
afterEach(() => vi.restoreAllMocks());

describe.skipIf(!enabled)("authorized local novel contracts without any provider request", () => {
  it("persists metadata and canonical editable episodes, reuses the original child and switches the active reference", async () => {
    const calls: { method: string; path: string; status?: number }[] = [];
    let journal: Journal | undefined;
    let forbidden = 0;
    const cookies = new Map<string, string>();
    const credential = JSON.parse(await fs.readFile(path.join(root, ".local", "deployment-login.json"), "utf8"));
    const transport: typeof fetch = async (input, init) => {
      const url = new URL(String(input));
      const method = init?.method ?? "GET";
      if (url.origin !== "http://127.0.0.1:8790" || !url.pathname.startsWith("/api/v1/") || url.pathname.startsWith("/api/v1/runtime/") && method !== "GET") { forbidden++; throw new Error("provider and foreign-origin writes are forbidden in this local contract"); }
      const entry = { method, path: url.pathname, status: undefined as number | undefined }; calls.push(entry);
      if (method === "POST" && url.pathname === "/api/v1/projects" && journal) {
        const value = JSON.parse(String(init?.body)) as Record<string, string>;
        const operationId = new Headers(init?.headers).get("Idempotency-Key");
        if (!operationId) throw new Error("project creation requires its persisted operation identity");
        if (!journal.creates.some((item) => item.operationId === operationId)) journal.creates.push({ operationId, actorId: value.actorId, workspaceId: value.workspaceId, name: value.name, kind: value.kind, description: value.description });
        await durable(journalPath, journal);
      }
      const headers = new Headers(init?.headers);
      headers.set("Origin", origin);
      if (cookies.size) headers.set("Cookie", [...cookies].map(([key, value]) => `${key}=${value}`).join("; "));
      const response = await fetch(url, { ...init, headers, redirect: "error" });
      for (const value of response.headers.getSetCookie()) { const pair = value.split(";", 1)[0]; const at = pair.indexOf("="); if (at > 0) cookies.set(pair.slice(0, at), pair.slice(at + 1)); }
      entry.status = response.status;
      return response;
    };
    const client = createHttp({ base, fetchImpl: transport, retryDelayMs: 10 });
    vi.spyOn(api, "request").mockImplementation((...args) => client.request(...args));
    vi.spyOn(api, "setCsrf").mockImplementation((token) => client.setCsrf(token));
    let success = false;
    let scope: NovelScope | undefined;
    let finalRef: EpisodeDocRef | undefined;
    try {
      const account = await client.request<Session>("POST", "/auth/login", credential);
      client.setCsrf(account.csrfToken);
      expect(["owner", "editor", "admin"].includes(account.workspace.role ?? account.role)).toBe(true);
      let mayCreate = false;
      try { journal = JSON.parse(await fs.readFile(journalPath, "utf8")); }
      catch (error) {
        if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
        journal = { operationId: crypto.randomUUID(), actorId: account.user.id, workspaceId: account.workspace.id, creates: [] };
        await durable(journalPath, journal); mayCreate = true;
      }
      expect(journal!.actorId === account.user.id && journal!.workspaceId === account.workspace.id).toBe(true);
      if (!journal!.projectId) {
        if (mayCreate) {
          try { await client.request<ProjectRow>("POST", "/projects", { name: "[验收] 小说正文合同 1020", kind: "narrative", description: "独立本机合同检查；只保存文字与引用，不调用模型。", actorId: account.user.id, workspaceId: account.workspace.id }, { "Idempotency-Key": journal!.operationId }); }
          catch { /* Only the original committed receipt can supply the project. */ }
        }
        const receipt = await client.request<{ actorId: string; workspaceId: string; operationId: string; project: ProjectRow }>("GET", `/project-creation-requests/${journal!.operationId}`);
        expect(receipt.operationId === journal!.operationId && receipt.actorId === account.user.id && receipt.workspaceId === account.workspace.id).toBe(true);
        journal!.projectId = receipt.project.id; journal!.branchId = receipt.project.branchId; await durable(journalPath, journal);
      }
      const parent = await client.request<Snapshot>("GET", `/projects/${journal!.projectId}?branchId=${journal!.branchId}`);
      const placed = new Set(parent.boardItems.map((item) => item.entityId));
      const main = parent.entities.filter((entity) => entity.type === "script" && placed.has(entity.id));
      expect(main.length === 1).toBe(true);
      scope = { projectId: parent.project.id, branchId: parent.project.branchId, scriptId: main[0].id };
      if (journal!.completed && journal!.finalRef) {
        const existing = await readNovelEpisodeDocument(journal!.finalRef);
        expect(existing.ref.bodyHash === journal!.finalRef.bodyHash).toBe(true);
        finalRef = existing.ref; success = true;
        return;
      }
      const previous = (await loadNovelRecords(scope)).find((record) => record.kind === "contract" && record.key === "metadata");
      const note = await saveNovelRecord(scope, "contract", "metadata", { version: 1, purpose: "local-readback", state: "checked" }, previous?.revision ?? null);
      const metadata = (await loadNovelRecords(scope)).find((record) => record.id === note.id);
      expect(metadata?.revision === note.revision).toBe(true);
      const checkedParent = await client.request<Snapshot>("GET", `/projects/${scope.projectId}?branchId=${scope.branchId}`);
      expect(!checkedParent.boardItems.some((item) => item.entityId === note.id)).toBe(true);
      const sourceHash = await novelStoreHash("original local fixture source");
      const outlineHash = await novelStoreHash("approved local fixture outline");
      const firstBody = "第1集\n\n周宁拿起黄铜钥匙，打开北门。";
      const secondBody = "第1集\n\n周宁将黄铜钥匙放进红布袋，再打开北门。";
      const thirdBody = "第1集\n\n周宁把红布袋交给孙师傅，两人从北门离开。";
      const input = { number: 1, title: "夜班钥匙合同", body: firstBody, sourceHash, outlineHash };
      const first = await writeNovelEpisodeDocument(scope, input);
      const read = await readNovelEpisodeDocument(first);
      expect(read.ref.bodyHash === await novelStoreHash(firstBody)).toBe(true);
      const edited = await writeNovelEpisodeDocument(scope, { ...input, body: secondBody }, first);
      expect(edited.documentId === first.documentId && edited.contentRevision > first.contentRevision).toBe(true);
      let conflict = false;
      try { await writeNovelEpisodeDocument(scope, { ...input, body: "过时修改" }, first); } catch (error) { conflict = (error as { code?: string }).code === "episode_document_conflict"; }
      expect(conflict).toBe(true);
      const handoffInput = { ...input, body: secondBody, settings: { ...DEFAULT_NOVEL_SETTINGS } };
      const child = await ensureNovelEpisodeProject(scope, handoffInput);
      const projectCreatesBeforeRepeat = calls.filter((call) => call.method === "POST" && call.path === "/api/v1/projects").length;
      const repeated = await ensureNovelEpisodeProject(scope, handoffInput);
      expect(repeated.projectId === child.projectId && repeated.scriptId === child.scriptId).toBe(true);
      expect(calls.filter((call) => call.method === "POST" && call.path === "/api/v1/projects").length === projectCreatesBeforeRepeat).toBe(true);
      const childRef = await resolveNovelEpisodeDocument(child.projectId, child.scriptId);
      expect(childRef.documentId !== edited.documentId).toBe(true);
      const oldPointer = (await loadNovelRecords(scope)).find((record) => record.kind === "contract" && record.key === "active-episode");
      await saveNovelRecord(scope, "contract", "active-episode", { number: 1, documentRef: childRef, historyRef: edited }, oldPointer?.revision ?? null);
      finalRef = await writeNovelEpisodeDocument(scope, { ...input, body: thirdBody }, childRef);
      const current = await readNovelEpisodeDocument(childRef);
      expect(current.ref.bodyHash === finalRef.bodyHash && current.ref.scriptId === child.scriptId).toBe(true);
      expect((await readNovelEpisodeDocument(edited)).ref.bodyHash === edited.bodyHash).toBe(true);
      const records = await loadNovelRecords(scope);
      expect(records.every((record) => ![firstBody, secondBody, thirdBody].some((body) => JSON.stringify(record.value).includes(body) || JSON.stringify(record.value).includes(JSON.stringify(body).slice(1, -1))))).toBe(true);
      expect(forbidden === 0 && !calls.some((call) => call.method === "POST" && call.path.startsWith("/api/v1/runtime/"))).toBe(true);
      journal!.completed = true; journal!.childProjectId = child.projectId; journal!.childScriptId = child.scriptId; journal!.finalRef = finalRef; await durable(journalPath, journal);
      success = true;
    } catch {
      throw new Error("Local novel contract failed; inspect the safe result file and original operation IDs.");
    } finally {
      await durable(resultPath, { pass: success, projectId: scope?.projectId ?? journal?.projectId, childProjectId: finalRef?.projectId ?? journal?.childProjectId, scriptId: finalRef?.scriptId, documentId: finalRef?.documentId, runtimeWriteCount: calls.filter((call) => call.method === "POST" && call.path.startsWith("/api/v1/runtime/")).length, forbiddenCount: forbidden, requests: calls });
    }
  }, 120000);
});
