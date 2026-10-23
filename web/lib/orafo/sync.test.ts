import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project, Shot } from "@/lib/studio";
import { planCommands, type PlannedCommand } from "./diff";
import { ids, snapshotFixture } from "./fixtures";
import { OrafoApiError } from "./http";
import { snapshotToProject, type SyncIndex } from "./mapping";
import { applyResult, ProjectSync } from "./sync";
import { creationSkillFingerprint } from "./creation-skills";
import type { CommandResult, Snapshot } from "./types";

type Sent = { command: PlannedCommand; expected: Record<string, number> };

function harness(options: { fail?: (command: PlannedCommand, n: number) => Error | null; snapshot?: () => Snapshot; initial?: () => Snapshot } = {}) {
  const sent: Sent[] = [];
  const remote: Project[] = [];
  const snapshots: Snapshot[] = [];
  const errors: string[] = [];
  let revision = 100;
  const transport = vi.fn(async (command: PlannedCommand, index: SyncIndex): Promise<CommandResult> => {
    const failure = options.fail?.(command, sent.length);
    sent.push({ command, expected: { ...command.expected } });
    if (failure) throw failure;
    revision += 1;
    const touched = Object.fromEntries(Object.keys(command.expected).map((id) => [id, (command.expected[id] ?? 0) + 1]));
    return { commandId: `c${sent.length}`, projectRevision: index.projectRevision + 1, revisions: { ...touched, branch: revision } };
  });
  const fetchSnapshot = vi.fn(async () => (options.snapshot ?? snapshotFixture)());
  const sync = new ProjectSync({
    initial: snapshotToProject((options.initial ?? snapshotFixture)()),
    transport,
    fetchSnapshot,
    onRemote: (project) => remote.push(project),
    onSnapshot: (snapshot) => snapshots.push(snapshot),
    onError: (message) => errors.push(message),
    debounceMs: 500,
  });
  return { sync, sent, remote, snapshots, errors, transport, fetchSnapshot };
}

const rename = (project: Project, title: string): Project => ({ ...project, characters: project.characters.map((c) => (c.id === ids.char2 ? { ...c, title } : c)) });
const adopt = (project: Project, edit: Partial<Shot> = {}): Project => ({ ...project, shots: project.shots.map((s) => (s.id === ids.shot1 ? { ...s, takeId: ids.takeNew, ...edit } : s)) });
const conflict = () => new OrafoApiError(409, { code: "revision_conflict", message: "作品已被修改" });
const bare = (): Snapshot => ({ ...snapshotFixture(), entities: [], boardItems: [], relations: [], takes: [], clips: [] });

describe("ProjectSync", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());
  it("counts an in-flight local edit as pending until its command finishes", async () => {
    const { sync, transport } = harness(); let release!: (value: CommandResult) => void;
    transport.mockImplementationOnce(() => new Promise(resolve => { release = resolve; }));
    sync.update(rename(sync.project, "正在写入")); const writing = sync.flush();
    expect(transport).toHaveBeenCalledTimes(1); expect(sync.hasPendingEdits).toBe(true);
    release({ commandId: "ack", projectRevision: 3, revisions: { [ids.char2]: 3 } }); await writing;
    expect(sync.hasPendingEdits).toBe(false); sync.dispose();
  });
  it("does not classify a plain snapshot read as a local pending edit", async () => {
    const { sync, fetchSnapshot, transport } = harness(); let release!: (value: Snapshot) => void;
    fetchSnapshot.mockImplementationOnce(() => new Promise(resolve => { release = resolve; }));
    const reading = sync.refresh(); expect(fetchSnapshot).toHaveBeenCalledTimes(1);
    expect(sync.hasPendingEdits).toBe(false); expect(transport).not.toHaveBeenCalled();
    release(snapshotFixture()); await reading; expect(sync.hasPendingEdits).toBe(false); sync.dispose();
  });

  it("coalesces rapid edits into one command with the latest value", async () => {
    const { sync, sent } = harness();
    const base = sync.project;
    expect(sync.hasPendingEdits).toBe(false);
    sync.update(rename(base, "甲"));
    sync.update(rename(base, "甲乙"));
    sync.update(rename(base, "甲乙丙"));
    expect(sync.hasPendingEdits).toBe(true);
    await vi.advanceTimersByTimeAsync(499);
    expect(sent).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(1);
    await sync.flush();
    expect(sent.map((s) => s.command.payload)).toEqual([{ id: ids.char2, title: "甲乙丙" }]);
    expect(sync.hasPendingEdits).toBe(false);
  });

  it("keeps a fresh legacy snapshot with missing shot numbers out of the pending edit queue", async () => {
    const legacy = () => {
      const snapshot = snapshotFixture();
      for (const entity of snapshot.entities) if (entity.type === "shot" && entity.properties) delete entity.properties.shotNumber;
      return snapshot;
    };
    const { sync, sent, fetchSnapshot } = harness({ initial: legacy, snapshot: legacy });
    try {
      // A no-op planner may normalize old stored properties. That is not an
      // editor update and must not prevent a fresh save receipt.
      expect(planCommands(sync.project, sync.project, sync.index).length).toBeGreaterThan(0);
      expect(sync.hasPendingEdits).toBe(false);
      await sync.refresh();
      expect(fetchSnapshot).toHaveBeenCalledTimes(1);
      expect(sent).toEqual([]);
      expect(sync.hasPendingEdits).toBe(false);
    } finally { sync.dispose(); }
  });

  it("uses the revision returned by the previous command", async () => {
    const { sync, sent } = harness();
    sync.update(rename(sync.project, "一"));
    await sync.flush();
    sync.update(rename(sync.project, "二"));
    await sync.flush();
    expect(sent.map((s) => s.expected[ids.char2])).toEqual([2, 3]);
  });

  it("never rebases a strict creation candidate after CAS conflict or queues it for later automatic saving", async () => {
    let reads = 0;
    const competing = snapshotFixture();
    competing.entities.find(entity => entity.id === ids.char2)!.content = "另一位作者刚保存的人物设定";
    competing.entities.find(entity => entity.id === ids.char2)!.revision++;
    const { sync, sent } = harness({ fail: () => conflict(), snapshot: () => reads++ === 0 ? snapshotFixture() : competing });
    const source = creationSkillFingerprint(sync.project);
    const next = { ...sync.project, characters: sync.project.characters.map(card => card.id === ids.char2 ? { ...card, prompt: "等待审阅的模型设定" } : card) };
    try {
      await expect(sync.adoptCreationSkill(next, source, creationSkillFingerprint)).rejects.toMatchObject({ code: "revision_conflict" });
      expect(sent).toHaveLength(1);
      expect(sync.project.characters.find(card => card.id === ids.char2)?.prompt).toBe("另一位作者刚保存的人物设定");
      expect(sync.hasPendingEdits).toBe(false);
      await sync.flush();
      await vi.advanceTimersByTimeAsync(60_000);
      await expect(sync.adoptCreationSkill(next, source, creationSkillFingerprint)).rejects.toThrow("已改变");
      expect(sent).toHaveLength(1);
    } finally { sync.dispose(); }
  });

  it("confirms an already persisted same candidate after a lost acknowledgement without sending a second command", async () => {
    const database = snapshotFixture();
    const { sync, sent } = harness({ snapshot: () => structuredClone(database), fail: command => {
      const entity = database.entities.find(item => item.id === command.payload.id)!;
      entity.content = command.payload.content;
      entity.revision++;
      return new Error("original acknowledgement lost");
    } });
    const source = creationSkillFingerprint(sync.project);
    const next = { ...sync.project, characters: sync.project.characters.map(card => card.id === ids.char2 ? { ...card, prompt: "确已保存的人物设定" } : card) };
    try {
      await expect(sync.adoptCreationSkill(next, source, creationSkillFingerprint)).rejects.toThrow("acknowledgement lost");
      expect(sync.hasPendingEdits).toBe(false);
      const saved = await sync.adoptCreationSkill(next, source, creationSkillFingerprint);
      expect(creationSkillFingerprint(saved)).toBe(creationSkillFingerprint(next));
      expect(sent).toHaveLength(1);
    } finally { sync.dispose(); }
  });

  it("stops the remaining strict batch when newer typing arrives in flight and saves that draft without undoing the completed card", async () => {
    const database = snapshotFixture(), remote: Project[] = [], sent: PlannedCommand[] = [];
    let release!: () => void, entered!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    const firstCommand = new Promise<void>(resolve => { entered = resolve; });
    const sync = new ProjectSync({ initial: snapshotToProject(structuredClone(database)),
      fetchSnapshot: async () => structuredClone(database), onRemote: project => remote.push(project), onError: message => { throw new Error(message); },
      transport: async command => {
        sent.push(command);
        if (sent.length === 1) { entered(); await gate; }
        expect(command.type).toBe("entity.update");
        const entity = database.entities.find(row => row.id === command.payload.id)!;
        expect(command.expected[entity.id]).toBe(entity.revision);
        if (Object.hasOwn(command.payload, "content")) entity.content = structuredClone(command.payload.content);
        if (command.payload.properties) entity.properties = structuredClone(command.payload.properties as Record<string, unknown>);
        return { commandId: crypto.randomUUID(), projectRevision: ++database.project.revision, revisions: { [entity.id]: ++entity.revision } };
      },
    });
    const original = sync.project, source = creationSkillFingerprint(original);
    const next = { ...original, characters: original.characters.map(card => ({ ...card, prompt: `模型设定：${card.title}` })) };
    try {
      const adoption = sync.adoptCreationSkill(next, source, creationSkillFingerprint);
      const rejected = expect(adoption).rejects.toThrow("新稿");
      await firstCommand;
      const newDraft = { ...original, script: { ...original.script, prompt: "作者在保存途中继续写下的新正文。" } };
      sync.update(newDraft);
      release(); await rejected;
      expect(sent.map(command => command.payload.id)).toEqual([ids.char1]);
      expect(sync.project.script.prompt).toBe(newDraft.script.prompt);
      expect(sync.hasPendingEdits).toBe(true); expect(remote).toEqual([]);
      await sync.flush(); await sync.refresh();
      expect(sent.map(command => command.payload.id)).toEqual([ids.char1, ids.story]);
      expect(sync.project.script.prompt).toBe(newDraft.script.prompt);
      expect(sync.project.characters.find(card => card.id === ids.char1)?.prompt).toBe(`模型设定：${original.characters[0].title}`);
      expect(sync.project.characters.find(card => card.id === ids.char2)?.prompt).toBe(original.characters[1].prompt);
      expect(sync.hasPendingEdits).toBe(false);
    } finally { release(); sync.dispose(); }
  });

  it("reloads and reports when the server has a newer version", async () => {
    const newer = () => {
      const s = snapshotFixture();
      s.entities = s.entities.map((e) => (e.id === ids.char2 ? { ...e, title: "别处改的", revision: 7 } : e));
      return s;
    };
    const { sync, remote, errors } = harness({ fail: () => new OrafoApiError(409, { code: "revision_conflict", message: "作品已被修改" }), snapshot: newer });
    sync.update(rename(sync.project, "本机改的"));
    await sync.flush();
    expect(errors).toEqual(["内容已在别处更新，已载入最新版本"]);
    expect(remote.at(-1)?.characters.find((c) => c.id === ids.char2)?.title).toBe("别处改的");
    expect(sync.index.entities[ids.char2].revision).toBe(7);
  });

  it("refreshes the index after structural commands", async () => {
    const created = "99999999-9999-4999-8999-999999999999";
    const after = () => {
      const s = snapshotFixture();
      s.entities.push({ id: created, type: "location", title: "灯塔", content: "", properties: {}, revision: 1 });
      s.boardItems.push({ id: "board-new", entityId: created, x: 0, y: 0, revision: 1 });
      return s;
    };
    const { sync, fetchSnapshot } = harness({ snapshot: after });
    const next = { ...sync.project, scenes: [...sync.project.scenes, { id: created, title: "灯塔", prompt: "", image: "", position: { x: 0, y: 0 } }] };
    sync.update(next);
    await sync.flush();
    expect(fetchSnapshot).toHaveBeenCalledTimes(1);
    expect(sync.index.entities[created]).toMatchObject({ revision: 1, boardItemId: "board-new" });
  });

  const created = "99999999-9999-4999-8999-999999999999";
  const withScene = () => {
    const s = snapshotFixture();
    s.entities.push({ id: created, type: "location", title: "灯塔", content: "", properties: {}, revision: 1 });
    s.boardItems.push({ id: "board-new", entityId: created, x: 0, y: 0, revision: 1 });
    return s;
  };
  const addScene = (project: Project, title = "灯塔"): Project => ({ ...project, scenes: [...project.scenes.filter((s) => s.id !== created), { id: created, title, prompt: "", image: "", position: { x: 0, y: 0 } }] });

  it("reloads before planning when the previous refresh failed", async () => {
    let reloads = 0;
    const { sync, sent } = harness({
      snapshot: () => {
        reloads += 1;
        if (reloads <= 2) throw new OrafoApiError(0, { code: "network", message: "连不上" });
        return withScene();
      },
    });
    sync.update(addScene(sync.project));
    await sync.flush();
    sync.update(addScene(sync.project, "灯塔二"));
    await sync.flush();
    expect(sent.map((s) => s.command.type)).toEqual(["entity.create", "entity.update"]);
    expect(sent[1].command.payload).toEqual({ id: created, title: "灯塔二" });
  });

  it("does not resend a create that succeeded before the session expired", async () => {
    let signedOut = true;
    const { sync, sent } = harness({
      fail: (command) => (command.type === "board.move" && signedOut ? new OrafoApiError(401, { code: "unauthenticated", message: "请登录" }) : null),
      snapshot: withScene,
    });
    const next = addScene(sync.project);
    next.characters = next.characters.map((c) => (c.id === ids.char1 ? { ...c, position: { x: 777, y: 7 } } : c));
    sync.update(next);
    await sync.flush();
    signedOut = false;
    sync.resume();
    await sync.flush();
    expect(sent.map((s) => s.command.type)).toEqual(["entity.create", "board.move", "board.move"]);
  });

  it("only replays or blames someone else for genuine revision conflicts", async () => {
    const { sync, sent, errors } = harness({ fail: () => new OrafoApiError(409, { code: "conflict", message: "资源已存在，请刷新后重试" }) });
    sync.update(rename(sync.project, "任意"));
    await sync.flush();
    expect(sent).toHaveLength(1);
    expect(errors).toEqual(["保存失败：资源已存在，请刷新后重试"]);
  });

  it("replaces a save error that contains an address or token", async () => {
    const { sync, errors } = harness({ fail: () => new OrafoApiError(409, { code: "conflict", message: "没有保存 http://127.0.0.1:8790/api?token=secret" }) });
    sync.update(rename(sync.project, "任意"));
    await sync.flush();
    expect(errors).toEqual(["保存失败：请再试一次"]);
  });

  it("removes the card from the canvas when the object is still referenced elsewhere", async () => {
    const { sync, sent, errors } = harness({ fail: (command) => (command.type === "entity.delete" ? new OrafoApiError(409, { code: "resource_in_use", message: "对象仍有引用" }) : null) });
    sync.update({ ...sync.project, characters: sync.project.characters.filter((c) => c.id !== ids.char2) });
    await sync.flush();
    expect(sent.map((s) => s.command.type)).toEqual(["entity.delete", "board.item.delete"]);
    expect(errors).toEqual([]);
  });

  it("reports edits that the backend cannot take", async () => {
    const structured = () => ({ ...snapshotFixture(), scripts: [{ id: "d", entityId: ids.story }] });
    const sent: PlannedCommand[] = [];
    const errors: string[] = [];
    const sync = new ProjectSync({
      initial: snapshotToProject(structured()),
      transport: async (command, index) => {
        sent.push(command);
        return { commandId: "c", projectRevision: index.projectRevision + 1, revisions: {} };
      },
      fetchSnapshot: async () => structured(),
      onRemote: () => undefined,
      onError: (message) => errors.push(message),
    });
    sync.update({ ...sync.project, script: { ...sync.project.script, prompt: "改了正文" } });
    await sync.flush();
    expect(sent).toEqual([]);
    expect(errors).toEqual(["这个剧本已开启结构化稿，正文要在剧本编辑器里修改，这次的正文改动没有保存"]);
  });

  it("dispatches every pending command at once when the page is closing", () => {
    const { sync, sent } = harness();
    const next = rename(sync.project, "关页前改的");
    next.shots = next.shots.map((s, i) => (i === 0 ? { ...s, position: { x: 999, y: 1 } } : s));
    sync.update(next);
    sync.flushNow();
    expect(sent.map((s) => s.command.type)).toEqual(["entity.update", "board.move"]);
  });

  it("keeps edits while signed out and sends them after resume", async () => {
    let signedOut = true;
    const { sync, sent } = harness({ fail: () => (signedOut ? new OrafoApiError(401, { code: "unauthenticated", message: "请登录" }) : null) });
    sync.update(rename(sync.project, "离线时改的"));
    await sync.flush();
    expect(sent).toHaveLength(1);
    expect(sync.hasPendingEdits).toBe(true);
    await sync.refresh();
    expect(sync.hasPendingEdits).toBe(true);
    expect(sent).toHaveLength(1);
    signedOut = false;
    sync.resume();
    await sync.flush();
    expect(sent).toHaveLength(2);
    expect(sent[1].command.payload).toEqual({ id: ids.char2, title: "离线时改的" });
    expect(sync.project.characters.find((c) => c.id === ids.char2)?.title).toBe("离线时改的");
    expect(sync.hasPendingEdits).toBe(false);
  });

  it.each([400, 403, 422])("retains refused edits (%s) through background reads and retries only after an explicit save retry", async (status) => {
    let refused = true;
    const { sync, sent, remote, errors } = harness({ fail: () => refused ? new OrafoApiError(status, { code: "save_refused", message: "保存被拒绝" }) : null });
    const draft = { ...rename(sync.project, "未存的改名"), script: { ...sync.project.script, prompt: "未存的正文" } };
    try {
      sync.update(draft);
      await sync.flush();
      expect(sync.project).toEqual(draft);
      expect(sync.hasPendingEdits).toBe(true);
      expect(remote).toEqual([]);
      expect(errors).toEqual(["保存失败：保存被拒绝；未保存的修改已保留"]);
      await sync.refresh();
      sync.flushNow();
      await vi.advanceTimersByTimeAsync(30_000);
      await sync.flush();
      expect(sent).toHaveLength(1);
      expect(sync.project).toEqual(draft);
      expect(sync.hasPendingEdits).toBe(true);
      expect(remote).toEqual([]);
      // Session changes do not restart validation or permission refusals.
      sync.resume();
      await sync.flush();
      expect(sent).toHaveLength(1);
      await sync.retryRefusedEdits();
      expect(sent).toHaveLength(2);
      expect(sync.project).toEqual(draft);
      expect(sync.hasPendingEdits).toBe(true);
      refused = false;
      await sync.retryRefusedEdits();
      expect(sent.slice(2).map(item => item.command.payload)).toEqual(expect.arrayContaining([
        expect.objectContaining({ id: ids.story, content: "未存的正文" }),
        expect.objectContaining({ id: ids.char2, title: "未存的改名" }),
      ]));
      expect(sync.hasPendingEdits).toBe(false);
      expect(sync.project).toEqual(draft);
    } finally { sync.dispose(); }
  });

  it("does not recreate an entity already saved before a later command was refused", async () => {
    const createdId = "44444444-4444-4444-8444-44444444444f";
    const created = { ...snapshotToProject(snapshotFixture()).project.scenes[0], id: createdId, title: "已成功新增的场景" };
    let refused = true;
    const { sync, sent } = harness({
      fail: (command) => refused && command.type === "board.move" ? new OrafoApiError(422, { code: "invalid_position", message: "位置不正确" }) : null,
      snapshot: () => {
        const snapshot = snapshotFixture();
        snapshot.entities.push({ id: createdId, type: "location", title: created.title, content: created.prompt, properties: {}, revision: 1 });
        snapshot.boardItems.push({ id: "board-created", entityId: createdId, ...created.position!, revision: 1 });
        return snapshot;
      },
    });
    try {
      sync.update({ ...sync.project, scenes: [...sync.project.scenes, created], characters: sync.project.characters.map(card => card.id === ids.char1 ? { ...card, position: { x: 777, y: 7 } } : card) });
      await sync.flush();
      expect(sent.map(item => item.command.type)).toEqual(["entity.create", "board.move"]);
      expect(sync.hasPendingEdits).toBe(true);
      refused = false;
      await sync.retryRefusedEdits();
      expect(sent.map(item => item.command.type)).toEqual(["entity.create", "board.move", "board.move"]);
      expect(sync.hasPendingEdits).toBe(false);
      expect(sync.project.scenes.some(scene => scene.id === createdId)).toBe(true);
    } finally { sync.dispose(); }
  });

  it("keeps the newest edit queued while a refused request and its failed recovery read are in flight", async () => {
    const { sync, transport, fetchSnapshot, remote } = harness();
    let refuse!: (error: Error) => void;
    transport.mockImplementationOnce(() => new Promise((_resolve, reject) => { refuse = reject; }));
    fetchSnapshot.mockRejectedValueOnce(new Error("read failed"));
    try {
      sync.update(rename(sync.project, "请求中的旧改名"));
      const saving = sync.flush();
      const latest = { ...rename(sync.project, "在途时新改名"), script: { ...sync.project.script, prompt: "在途时新正文" } };
      sync.update(latest);
      refuse(new OrafoApiError(403, { code: "forbidden", message: "无权保存" }));
      await saving;
      await sync.refresh();
      await vi.advanceTimersByTimeAsync(30_000);
      expect(transport).toHaveBeenCalledTimes(1);
      expect(sync.project).toEqual(latest);
      expect(sync.hasPendingEdits).toBe(true);
      expect(remote).toEqual([]);
    } finally { sync.dispose(); }
  });

  it("adopts behind a text edit of the same card with the revision that edit returned", async () => {
    const { sync, sent } = harness();
    sync.update(adopt(sync.project, { prompt: "老人拆信，窗外下雨" }));
    await sync.flush();
    expect(sent.map((s) => [s.command.type, s.expected])).toEqual([
      ["entity.update", { [ids.shot1]: 4 }],
      ["take.select", { [ids.takeNew]: 1, [ids.shot1]: 5 }],
    ]);
  });

  it("replays an edit onto the newest version after a revision conflict", async () => {
    let saved = false;
    const elsewhere = () => {
      const s = snapshotFixture();
      s.project = { ...s.project, revision: 12, name: saved ? "新名称" : s.project.name };
      s.entities = s.entities.map((e) => (e.id === ids.char2 ? { ...e, title: "别处改的", revision: 7 } : e));
      return s;
    };
    const { sync, sent, remote, errors } = harness({
      fail: (_command, n) => {
        if (n === 0) return conflict();
        saved = true;
        return null;
      },
      snapshot: elsewhere,
    });
    sync.update({ ...sync.project, title: "新名称" });
    await sync.flush();
    expect(sent.map((s) => [s.command.type, s.command.payload, s.expected])).toEqual([
      ["project.update", { name: "新名称" }, { [ids.project]: 9 }],
      ["project.update", { name: "新名称" }, { [ids.project]: 12 }],
    ]);
    expect(errors).toEqual([]);
    expect(sync.project.title).toBe("新名称");
    expect(remote.at(-1)?.characters.find((c) => c.id === ids.char2)?.title).toBe("别处改的");
  });

  it("saves an edit that conflicts three times in a row while the project keeps changing", async () => {
    let saved = false;
    let revision = 9;
    const { sync, sent, errors } = harness({
      fail: (_command, n) => {
        if (n < 3) return conflict();
        saved = true;
        return null;
      },
      snapshot: () => {
        const s = snapshotFixture();
        revision += 1;
        s.project = { ...s.project, revision, name: saved ? "新名称" : s.project.name };
        return s;
      },
    });
    sync.update({ ...sync.project, title: "新名称" });
    await sync.flush();
    expect(sent.map((s) => [s.command.type, s.expected[ids.project]])).toEqual([
      ["project.update", 9],
      ["project.update", 10],
      ["project.update", 11],
      ["project.update", 12],
    ]);
    expect(errors).toEqual([]);
    expect(sync.project.title).toBe("新名称");
  });

  it("loads the newest version after the fourth conflict in a row", async () => {
    const newer = () => {
      const s = snapshotFixture();
      s.entities = s.entities.map((e) => (e.id === ids.char2 ? { ...e, title: "别处改的", revision: 7 } : e));
      return s;
    };
    const { sync, sent, remote, errors } = harness({ fail: conflict, snapshot: newer });
    sync.update(rename(sync.project, "本机改的"));
    await sync.flush();
    expect(sent.map((s) => s.expected[ids.char2])).toEqual([2, 7, 7, 7]);
    expect(errors).toEqual(["内容已在别处更新，已载入最新版本"]);
    expect(remote.at(-1)?.characters.find((c) => c.id === ids.char2)?.title).toBe("别处改的");
  });

  it("gives every batch taken from the queue its own three replays", async () => {
    let typed: Project | null = null;
    const h: ReturnType<typeof harness> = harness({
      fail: (_command, n) => (n % 4 < 3 ? conflict() : null),
      snapshot: () => {
        if (typed) h.sync.update(typed);
        typed = null;
        return snapshotFixture();
      },
    });
    const first = rename(h.sync.project, "第一次");
    typed = rename(first, "第二次");
    h.sync.update(first);
    await h.sync.flush();
    expect(h.sent.map((s) => s.command.payload.title)).toEqual(["第一次", "第一次", "第一次", "第一次", "第二次", "第二次", "第二次", "第二次"]);
    expect(h.errors).toEqual([]);
  });

  it("merges an edit queued during a replay instead of undoing what changed elsewhere", async () => {
    let typed: Project | null = null;
    const h: ReturnType<typeof harness> = harness({
      fail: (_command, n) => (n === 0 ? conflict() : null),
      snapshot: () => {
        if (typed) h.sync.update(typed);
        typed = null;
        const s = snapshotFixture();
        s.entities = s.entities.map((e) => (e.id === ids.char1 ? { ...e, title: "别处改的", revision: 7 } : e));
        return s;
      },
    });
    const first = rename(h.sync.project, "第一次");
    typed = rename(first, "第二次");
    h.sync.update(first);
    await h.sync.flush();
    expect(h.sent.map((s) => s.command.payload)).toEqual([
      { id: ids.char2, title: "第一次" },
      { id: ids.char2, title: "第一次" },
      { id: ids.char2, title: "第二次" },
    ]);
  });

  it("refresh sends queued edits before reading and shows the snapshot only when nothing was queued", async () => {
    const { sync, sent, remote, snapshots, transport, fetchSnapshot } = harness();
    sync.update(rename(sync.project, "刷新前改的"));
    await sync.refresh();
    expect(sent.map((s) => s.command.type)).toEqual(["entity.update"]);
    expect(transport.mock.invocationCallOrder[0]).toBeLessThan(fetchSnapshot.mock.invocationCallOrder[0]);
    expect(remote).toHaveLength(0);
    expect(snapshots).toHaveLength(1);
    expect(snapshots[0]).toBe(await fetchSnapshot.mock.results[0].value);
    await sync.refresh();
    expect(fetchSnapshot).toHaveBeenCalledTimes(2);
    expect(remote).toHaveLength(1);
    expect(snapshots).toHaveLength(2);
  });

  it("creates the entity of a placeholder card on demand, then reads the snapshot", async () => {
    const placeholder = snapshotToProject(bare()).project.shots[0].id;
    const created = () => {
      const s = bare();
      s.entities.push({ id: placeholder, type: "shot", title: "01", content: "", properties: { shotNumber: 1, durationSeconds: 5 }, revision: 1 });
      s.boardItems.push({ id: "board-shot", entityId: placeholder, x: 0, y: 0, revision: 1 });
      return s;
    };
    const { sync, sent, transport, fetchSnapshot } = harness({ initial: bare, snapshot: created });
    await sync.ensureEntity(placeholder);
    expect(sent.map((s) => [s.command.type, s.command.payload.id])).toEqual([["entity.create", placeholder]]);
    expect(transport.mock.invocationCallOrder[0]).toBeLessThan(fetchSnapshot.mock.invocationCallOrder[0]);
    expect(sync.index.entities[placeholder]).toMatchObject({ revision: 1, boardItemId: "board-shot" });
    await sync.ensureEntity(placeholder);
    expect(sent).toHaveLength(1);
    expect(fetchSnapshot).toHaveBeenCalledTimes(1);
  });

  it("leaves an adoption out of the page-close flush when the same card has another command", () => {
    const edited = harness();
    edited.sync.update(adopt(edited.sync.project, { prompt: "关页前改的" }));
    edited.sync.flushNow();
    expect(edited.sent.map((s) => s.command.type)).toEqual(["entity.update"]);
    const otherCard = harness();
    otherCard.sync.update(adopt(rename(otherCard.sync.project, "关页前改的")));
    otherCard.sync.flushNow();
    expect(otherCard.sent.map((s) => s.command.type)).toEqual(["entity.update", "take.select"]);
  });
});

describe("applyResult", () => {
  const result = (revisions: Record<string, number>): CommandResult => ({ commandId: "c", projectRevision: 10, revisions });

  it("moves the adoption to the selected take and clears every take of the card", () => {
    const { index } = snapshotToProject(snapshotFixture());
    applyResult(index, { type: "take.select", payload: { id: ids.takeNew }, entityIds: [ids.shot1], expected: {}, refetchAfter: true }, result({ [ids.takeNew]: 2, [ids.take]: 3, [ids.shot1]: 5 }));
    expect(index.takes[ids.takeNew]).toEqual({ revision: 2, entityId: ids.shot1, selected: true });
    expect(index.takes[ids.take]).toEqual({ revision: 3, entityId: ids.shot1, selected: false });
    expect(index.takes[ids.takeUpload].selected).toBe(false);
    expect(index.entities[ids.shot1].revision).toBe(5);
    applyResult(index, { type: "take.clear", payload: { entityId: ids.shot1 }, entityIds: [ids.shot1], expected: {}, refetchAfter: true }, result({ [ids.takeNew]: 3, [ids.shot1]: 6 }));
    expect([ids.take, ids.takeNew, ids.takeUpload].map((id) => index.takes[id].selected)).toEqual([false, false, false]);
    expect(index.takes[ids.takeNew].revision).toBe(3);
    expect(index.takes[ids.takeRef].selected).toBe(true);
  });
});
