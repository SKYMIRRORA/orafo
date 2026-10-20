import { describe, expect, it } from "vitest";
import { CanvasLogError, createCanvasLog, runCanvasAction } from "./canvas-log";

function clock(times: number[]) {
  let index = 0;
  return () => times[Math.min(index++, times.length - 1)];
}

function ids() {
  let n = 0;
  return () => `a${++n}`;
}

function log(capacity?: number, now = clock([10, 20, 30, 40, 50, 60])) {
  return createCanvasLog({ capacity, now, ids: ids() });
}

describe("canvas log trail", () => {
  it("reconstructs one drag from the gesture through the accepted command", () => {
    const journal = log();
    const opened = journal.begin({
      name: "node.drag",
      scope: { projectId: "p1", nodeId: "shot-a", view: "workflow" },
      fields: { count: 2 },
    });
    expect(opened.ok).toBe(true);
    if (!opened.ok) return;
    expect(journal.decide(opened.actionId, { dx: 4, dy: 0, guides: 2, locked: false }).ok).toBe(true);
    expect(journal.command(opened.actionId, { command: "entity.move", fields: { revisions: 1 } }).ok).toBe(true);
    expect(journal.outcome(opened.actionId, { status: "accepted", fields: { revision: 4 } }).ok).toBe(true);
    expect(journal.end(opened.actionId).ok).toBe(true);

    const trail = journal.trace(opened.actionId);
    expect(trail.map(event => event.phase)).toEqual(["began", "decided", "command", "outcome", "ended"]);
    expect(trail.map(event => event.seq)).toEqual([1, 2, 3, 4, 5]);
    expect(trail[0]).toMatchObject({
      at: 10,
      name: "node.drag",
      level: "info",
      scope: { projectId: "p1", nodeId: "shot-a", view: "workflow" },
      fields: { count: 2 },
    });
    expect(trail[1].fields).toEqual({ dx: 4, dy: 0, guides: 2, locked: false });
    expect(trail[2].scope.command).toBe("entity.move");
    expect(trail[3]).toMatchObject({ level: "info", fields: { revision: 4, status: "accepted" } });
    expect(journal.actions()).toEqual([{
      actionId: opened.actionId,
      name: "node.drag",
      status: "done",
      partial: false,
      firstAt: 10,
      lastAt: 50,
      projectId: "p1",
      nodeId: "shot-a",
      command: "entity.move",
    }]);
    expect(journal.failures()).toEqual([]);
  });

  it("keeps a link refusal on the failure list and never invents a command", () => {
    const journal = log();
    const shown = runCanvasAction(journal, { name: "node.link", scope: { nodeId: "shot-b" } }, step => {
      step.refuse({ code: "LINK_REFUSED", shown: "两个分镜之间不连线" });
      return "两个分镜之间不连线";
    });
    expect(shown).toBe("两个分镜之间不连线");
    const trail = journal.trace(journal.actions()[0].actionId);
    expect(trail.map(event => event.phase)).toEqual(["began", "refused", "ended"]);
    expect(trail.some(event => event.phase === "command")).toBe(false);
    expect(trail[1]).toMatchObject({
      level: "warn",
      fault: { code: "LINK_REFUSED", shown: "两个分镜之间不连线" },
    });
    expect(journal.failures()).toEqual([trail[1]]);
    expect(journal.actions()[0].status).toBe("refused");
  });

  it("finds a revision conflict by the node and keeps the Chinese the screen showed", () => {
    const journal = log();
    const opened = journal.begin({ name: "node.move", scope: { nodeId: "shot-a", projectId: "p1" } });
    if (!opened.ok) throw new Error(opened.reason);
    journal.command(opened.actionId, { command: "entity.move" });
    journal.outcome(opened.actionId, {
      status: "conflict",
      fault: { code: "REVISION_CONFLICT", shown: "内容已在别处更新，已载入最新版本" },
    });
    journal.end(opened.actionId);
    journal.begin({ name: "node.link", scope: { nodeId: "shot-b", projectId: "p1" } });

    const found = journal.failures({ nodeId: "shot-a", name: "node.move" });
    expect(found).toHaveLength(1);
    expect(found[0]).toMatchObject({
      level: "error",
      phase: "outcome",
      fields: { status: "conflict" },
      fault: { code: "REVISION_CONFLICT", shown: "内容已在别处更新，已载入最新版本" },
    });
    expect(journal.actions()[0].status).toBe("failed");
    expect(journal.failures({ nodeId: "shot-b" })).toEqual([]);
  });

  it("accepts a local decision once, and a conflict still needs a command", () => {
    const journal = log();
    const opened = journal.begin({ name: "node.drag" });
    if (!opened.ok) throw new Error(opened.reason);
    expect(journal.accept(opened.actionId, { guides: 1 }).ok).toBe(true);
    expect(journal.accept(opened.actionId)).toEqual({ ok: false, reason: "duplicate-accept" });
    expect(journal.trace(opened.actionId).map(event => event.phase)).toEqual(["began", "accepted"]);
    expect(journal.outcome(opened.actionId, {
      status: "conflict",
      fault: { code: "REVISION_CONFLICT", shown: "内容已在别处更新，已载入最新版本" },
    })).toEqual({ ok: false, reason: "outcome-without-command" });
    expect(journal.failures({ name: "node.drag" })).toEqual([]);
  });

  it("separates interleaved gestures", () => {
    const journal = log();
    const first = journal.begin({ name: "node.drag", scope: { nodeId: "shot-a" } });
    const second = journal.begin({ name: "node.link", scope: { nodeId: "shot-b" } });
    if (!first.ok || !second.ok) throw new Error("begin");
    journal.decide(second.actionId, { guides: 0 });
    journal.decide(first.actionId, { dx: 4 });
    expect(journal.trace(first.actionId).map(event => event.phase)).toEqual(["began", "decided"]);
    expect(journal.trace(second.actionId).map(event => event.fields.guides ?? "began")).toEqual(["began", 0]);
  });
});

describe("canvas log safety", () => {
  it("does not store a prompt, a token, or an address", () => {
    const journal = log();
    const opened = journal.begin({ name: "node.drag", fields: { prompt: "夜戏台词", count: 1 } });
    expect(opened).toEqual({ ok: false, reason: "fields" });
    const rejected = journal.failures()[0];
    expect(rejected).toMatchObject({ name: "canvas.log", phase: "refused", fields: { reason: "fields", key: "prompt" } });
    expect(journal.actions()).toEqual([]);

    const again = journal.begin({ name: "node.drag" });
    if (!again.ok) throw new Error(again.reason);
    expect(journal.decide(again.actionId, { note: "凭证 token=abc", dx: 4 }).ok).toBe(true);
    expect(journal.decide(again.actionId, { api_key: "sk-live" }).ok).toBe(false);
    const dumped = JSON.stringify(journal.export());
    expect(dumped).not.toContain("夜戏台词");
    expect(dumped).not.toContain("token=abc");
    expect(dumped).not.toContain("sk-live");
    expect(journal.trace(again.actionId)[1].fields).toEqual({ dx: 4, withheld: "note" });
  });

  it("drops an unsafe shown string instead of archiving it", () => {
    const journal = log();
    const opened = journal.begin({ name: "node.link" });
    if (!opened.ok) throw new Error(opened.reason);
    expect(journal.refuse(opened.actionId, { code: "LINK_REFUSED", shown: "save failed" })).toEqual({ ok: false, reason: "shown" });
    expect(journal.refuse(opened.actionId, { code: "LINK_REFUSED", shown: "连不上 http://127.0.0.1:8790/api" })).toEqual({ ok: false, reason: "shown" });
    expect(journal.trace(opened.actionId).map(event => event.phase)).toEqual(["began"]);
    expect(JSON.stringify(journal.export())).not.toContain("127.0.0.1");
    expect(journal.actions()[0].status).toBe("open");
  });

  it("records a local failure with the same Chinese fallback the screen uses", () => {
    const journal = log();
    expect(() => runCanvasAction(journal, { name: "node.save" }, () => {
      throw new Error("保存没有完成 http://127.0.0.1:8790/api");
    })).toThrow("保存没有完成 http://127.0.0.1:8790/api");
    const outcome = journal.failures().find(event => event.phase === "outcome");
    expect(outcome).toMatchObject({
      level: "error",
      fields: { status: "local" },
      fault: { code: "LOCAL", shown: "请再试一次" },
    });
    expect(JSON.stringify(journal.export())).not.toContain("127.0.0.1");
    expect(journal.actions()[0].status).toBe("failed");
    expect(journal.trace(journal.actions()[0].actionId).at(-1)?.phase).toBe("ended");
  });
});

describe("canvas log troubleshooting buffer", () => {
  it("drops the oldest line, counts it, and marks the surviving action partial", () => {
    const journal = log(2);
    const opened = journal.begin({ name: "node.drag", scope: { nodeId: "shot-a" } });
    if (!opened.ok) throw new Error(opened.reason);
    journal.decide(opened.actionId, { dx: 4 });
    journal.outcome(opened.actionId, { status: "local", fault: { code: "LOCAL", shown: "操作没有完成，请再试一次" } });
    expect(journal.dropped).toBe(1);
    expect(journal.export().events.map(event => event.phase)).toEqual(["decided", "outcome"]);
    expect(journal.actions()[0]).toMatchObject({ status: "failed", partial: true });
    expect(journal.failures()).toHaveLength(1);

    journal.end(opened.actionId);
    expect(journal.export().events.map(event => event.phase)).toEqual(["outcome", "ended"]);
    expect(journal.actions()).toHaveLength(1);
    const next = journal.begin({ name: "node.link" });
    if (!next.ok) throw new Error(next.reason);
    expect(journal.export().events.map(event => event.phase)).toEqual(["ended", "began"]);
    expect(journal.dropped).toBe(3);
    journal.decide(next.actionId, { guides: 0 });
    expect(journal.actions().map(action => action.name)).toEqual(["node.link"]);
    expect(journal.dropped).toBe(4);
  });

  it("orders by sequence when the clock runs backwards", () => {
    const journal = createCanvasLog({ now: clock([30, 10, 20]), ids: ids() });
    const opened = journal.begin({ name: "node.drag" });
    if (!opened.ok) throw new Error(opened.reason);
    journal.decide(opened.actionId, { dx: 1 });
    journal.decide(opened.actionId, { dx: 2 });
    expect(journal.trace(opened.actionId).map(event => [event.seq, event.at, event.fields.dx ?? null])).toEqual([
      [1, 30, null],
      [2, 10, 1],
      [3, 20, 2],
    ]);
  });

  it("keeps the line when the sink throws", () => {
    const journal = createCanvasLog({
      now: clock([1]),
      ids: ids(),
      sink: () => { throw new Error("console failed"); },
    });
    const opened = journal.begin({ name: "node.drag" });
    expect(opened.ok).toBe(true);
    expect(journal.export().events).toHaveLength(1);
  });

  it("rejects an unknown action without inventing a summary", () => {
    const journal = log();
    expect(journal.decide("missing", { dx: 1 })).toEqual({ ok: false, reason: "unknown-action" });
    expect(journal.actions()).toEqual([]);
    expect(journal.failures()[0].fields.reason).toBe("unknown-action");
  });

  it("refuses a command after a local refusal and leaves the refusal in place", () => {
    const journal = log();
    const opened = journal.begin({ name: "node.link" });
    if (!opened.ok) throw new Error(opened.reason);
    journal.refuse(opened.actionId, { code: "LINK_REFUSED", shown: "两个分镜之间不连线" });
    expect(journal.command(opened.actionId, { command: "entity.link" })).toEqual({ ok: false, reason: "after-refuse" });
    expect(journal.trace(opened.actionId).map(event => event.phase)).toEqual(["began", "refused"]);
    expect(journal.actions()[0].status).toBe("refused");
  });

  it("fills the project from the bound session and lets one call override it", () => {
    const journal = log().bind({ projectId: "p1", view: "storyboard" });
    const opened = journal.begin({ name: "node.link", scope: { nodeId: "girl" } });
    if (!opened.ok) throw new Error(opened.reason);
    expect(journal.trace(opened.actionId)[0].scope).toEqual({ projectId: "p1", view: "storyboard", nodeId: "girl" });
    const other = journal.begin({ name: "node.drag", scope: { projectId: "p2", nodeId: "shot-a" } });
    if (!other.ok) throw new Error(other.reason);
    expect(journal.trace(other.actionId)[0].scope).toMatchObject({ projectId: "p2", view: "storyboard" });
  });

  it("does not consume an action id when the name is rejected", () => {
    const journal = log();
    expect(journal.begin({ name: "canvas.log" })).toEqual({ ok: false, reason: "name" });
    const opened = journal.begin({ name: "node.drag" });
    expect(opened).toMatchObject({ ok: true, actionId: "a1" });
  });

  it("returns a copy and leaves the journal unchanged when the caller mutates it", () => {
    const journal = log();
    const opened = journal.begin({ name: "node.drag", fields: { count: 1 } });
    if (!opened.ok) throw new Error(opened.reason);
    const exported = journal.export();
    exported.events[0].fields.count = 9;
    exported.dropped = 4;
    expect(journal.export().events[0].fields.count).toBe(1);
    expect(journal.dropped).toBe(0);
  });

  it("stops a canvas step when a later record is rejected", () => {
    const journal = log();
    let ran = false;
    expect(() => runCanvasAction(journal, { name: "Node.Drag" }, () => { ran = true; })).toThrow(CanvasLogError);
    expect(ran).toBe(false);
    expect(() => runCanvasAction(journal, { name: "node.drag" }, step => {
      step.decide({ prompt: "夜戏" });
    })).toThrow(CanvasLogError);
    expect(journal.trace(journal.actions()[0].actionId).some(event => event.phase === "decided")).toBe(false);
  });
});
