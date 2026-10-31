import { afterEach, describe, expect, it } from "vitest";
import { compileWorkSheet } from "./work-details";
import {
  buildMinimalTaskGraph,
  inputVersionOf,
  isMinimalTaskGraphChainId,
  minimalTaskGraphEmptyIsNotFailure,
  minimalTaskGraphPersistFailureMessage,
  minimalTaskGraphStorageKey,
  parseMinimalTaskGraph,
  persistMinimalTaskGraph,
  provenanceFromWorkDetail,
  restoreMinimalTaskGraph,
  syncImageMinimalTaskGraph,
  type MinimalTaskGraph,
  type StorageLike,
} from "./minimal-task-graph";

const CHAIN = "a1b2c3d4-e5f6-7890-abcd-ef1234567890";
const CHAIN_B = "b2c3d4e5-f6a7-8901-bcde-f12345678901";
const ID_CLARIFY = "11111111-1111-4111-8111-111111111111";
const ID_DELIVER = "22222222-2222-4222-8222-222222222222";
const ID_DELIVER_2 = "33333333-3333-4333-8333-333333333333";

function memoryStorage(seed: Record<string, string> = {}): StorageLike & { store: Record<string, string> } {
  const store = { ...seed };
  return {
    store,
    getItem(key: string) {
      return Object.prototype.hasOwnProperty.call(store, key) ? store[key] : null;
    },
    setItem(key: string, value: string) {
      store[key] = value;
    },
  };
}

function failingStorage(): StorageLike {
  return {
    getItem() {
      return null;
    },
    setItem() {
      throw new Error("quota");
    },
  };
}

afterEach(() => {
  try {
    localStorage?.removeItem(minimalTaskGraphStorageKey());
  } catch {
    /* ignore */
  }
});

describe("provenanceFromWorkDetail", () => {
  it("distinguishes requirement / inferred / default / ask / missing", () => {
    expect(provenanceFromWorkDetail({ label: "a", value: "v", source: "user_turn" }, "locked")).toBe("requirement");
    expect(provenanceFromWorkDetail({ label: "a", value: "v", source: "policy" }, "locked")).toBe("inferred");
    expect(provenanceFromWorkDetail({ label: "a", value: "v", source: "default" }, "defaults")).toBe("default");
    expect(provenanceFromWorkDetail({ label: "a", value: "v", source: "missing" }, "ask")).toBe("missing");
    expect(provenanceFromWorkDetail({ label: "a", value: "v", source: "user_turn" }, "ask")).toBe("ask");
  });
});

describe("buildMinimalTaskGraph", () => {
  it("builds a readable image chain with deliver node when materials exist", () => {
    const text = "为当前卡画一张雨夜门口的机器人";
    const sheet = compileWorkSheet(text);
    const graph = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      now: 1000,
      newId: () => ID_DELIVER,
    });
    expect(graph).not.toBeNull();
    expect(graph!.chainId).toBe(CHAIN);
    expect(graph!.workKind).toBe("image");
    expect(graph!.dispatched).toBe(false);
    expect(graph!.inputVersion).toBe(inputVersionOf(text));
    expect(graph!.nodes).toHaveLength(1);
    expect(graph!.nodes[0].id).toBe(ID_DELIVER);
    expect(graph!.nodes[0].role).toBe("deliver");
    expect(graph!.nodes[0].dependsOn).toEqual([]);
    expect(graph!.nodes[0].completionChecks.length).toBeGreaterThan(0);
    expect(graph!.nodes[0].details.some((d) => d.provenance === "requirement")).toBe(true);
    expect(graph!.nodes[0].details.some((d) => d.provenance === "default")).toBe(true);
    expect(graph!.nodes[0].details.some((d) => d.provenance === "missing")).toBe(false);
  });

  it("builds clarify→deliver when asks/missing; does not invent materials", () => {
    const text = "画一张";
    const sheet = compileWorkSheet(text);
    expect(sheet.ask.length).toBeGreaterThan(0);
    let n = 0;
    const ids = [ID_CLARIFY, ID_DELIVER];
    const graph = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      now: 1000,
      newId: () => ids[n++]!,
    });
    expect(graph!.nodes.map((node) => node.role)).toEqual(["clarify", "deliver"]);
    expect(graph!.nodes[0].id).toBe(ID_CLARIFY);
    expect(graph!.nodes[1].id).toBe(ID_DELIVER);
    expect(graph!.nodes[1].dependsOn).toEqual([ID_CLARIFY]);
    expect(graph!.nodes[0].details.some((d) => d.provenance === "missing" || d.provenance === "ask")).toBe(true);
  });

  it("reuses original node IDs on the same chain (never mint pretending same chain)", () => {
    const text = "画一张";
    const sheet = compileWorkSheet(text);
    let n = 0;
    const first = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      now: 1000,
      newId: () => [ID_CLARIFY, ID_DELIVER][n++]!,
    })!;
    const again = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      previous: first,
      now: 2000,
      newId: () => ID_DELIVER_2,
    })!;
    expect(again.chainId).toBe(CHAIN);
    expect(again.nodes.map((node) => node.id)).toEqual([ID_CLARIFY, ID_DELIVER]);
    expect(again.createdAt).toBe(1000);
    expect(again.updatedAt).toBe(2000);
  });

  it("returns null for unsupported work kinds", () => {
    const sheet = compileWorkSheet("帮我看看有哪些项目");
    expect(sheet.kind).toBe("discuss");
    expect(buildMinimalTaskGraph({ chainId: CHAIN, sheet, inputText: "帮我看看有哪些项目" })).toBeNull();
  });

  it("rejects non-UUID chain ids", () => {
    const sheet = compileWorkSheet("为当前卡画一张雨夜门口的机器人");
    expect(buildMinimalTaskGraph({ chainId: "local-only", sheet, inputText: "x" })).toBeNull();
    expect(isMinimalTaskGraphChainId(CHAIN)).toBe(true);
    expect(isMinimalTaskGraphChainId("local-only")).toBe(false);
  });
});

describe("persist + restore original IDs", () => {
  it("roundtrips graph with original chain and node IDs", () => {
    const text = "为当前卡画一张雨夜门口的机器人";
    const sheet = compileWorkSheet(text);
    const graph = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      now: 1000,
      newId: () => ID_DELIVER,
    })!;
    const storage = memoryStorage();
    const saved = persistMinimalTaskGraph(graph, storage);
    expect(saved.ok).toBe(true);
    if (!saved.ok) return;
    expect(saved.saved).toBe(true);

    const restored = restoreMinimalTaskGraph(CHAIN, storage);
    expect(restored.ok).toBe(true);
    if (!restored.ok || restored.empty) throw new Error("expected graph");
    expect(restored.graph.chainId).toBe(CHAIN);
    expect(restored.graph.nodes[0].id).toBe(ID_DELIVER);
    expect(restored.graph.inputVersion).toBe(graph.inputVersion);
    expect(restored.graph.dispatched).toBe(false);
    expect(parseMinimalTaskGraph(restored.graph)).toEqual(restored.graph);
  });

  it("empty restore is success, not failure", () => {
    const storage = memoryStorage();
    const restored = restoreMinimalTaskGraph(CHAIN, storage);
    expect(restored).toEqual({ ok: true, empty: true });
    expect(minimalTaskGraphEmptyIsNotFailure()).toBe(true);
    expect(restoreMinimalTaskGraph(CHAIN_B, storage).ok).toBe(true);
  });

  it("persist failure does not fake success", () => {
    const text = "为当前卡画一张雨夜门口的机器人";
    const sheet = compileWorkSheet(text);
    const graph = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      now: 1000,
      newId: () => ID_DELIVER,
    })!;
    const result = persistMinimalTaskGraph(graph, failingStorage());
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.saved).toBe(false);
    expect(result.reason).toBe("persist_failed");
    expect(result.message).toBe(minimalTaskGraphPersistFailureMessage());
    expect(result.graph?.chainId).toBe(CHAIN);
  });

  it("corrupt disk is failure distinct from empty", () => {
    const storage = memoryStorage({ [minimalTaskGraphStorageKey()]: "{not-json" });
    const restored = restoreMinimalTaskGraph(CHAIN, storage);
    expect(restored.ok).toBe(false);
    if (restored.ok) return;
    expect(restored.reason).toBe("corrupt");
    expect(restored.message).toContain("不是空链");
  });

  it("syncImageMinimalTaskGraph keeps original IDs across refresh simulation", () => {
    const text = "画一张";
    const sheet = compileWorkSheet(text);
    const storage = memoryStorage();
    let n = 0;
    const ids = [ID_CLARIFY, ID_DELIVER];
    const first = syncImageMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      storage,
      now: 1000,
      newId: () => ids[n++]!,
    });
    expect(first.status).toBe("ok");
    if (first.status !== "ok") return;
    const second = syncImageMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: text,
      storage,
      now: 2000,
      newId: () => ID_DELIVER_2,
    });
    expect(second.status).toBe("ok");
    if (second.status !== "ok") return;
    expect(second.graph.nodes.map((node) => node.id)).toEqual(first.graph.nodes.map((node) => node.id));
    expect(second.graph.chainId).toBe(CHAIN);
  });

  it("sync skips non-image without inventing a graph", () => {
    const sheet = compileWorkSheet("记住：我喜欢竖屏");
    const result = syncImageMinimalTaskGraph({
      chainId: CHAIN,
      sheet,
      inputText: "记住：我喜欢竖屏",
      storage: memoryStorage(),
    });
    expect(result).toEqual({ status: "unsupported" });
  });
});

describe("contract markers", () => {
  it("graphs never claim dispatch", () => {
    const text = "为当前卡画一张雨夜门口的机器人";
    const graph = buildMinimalTaskGraph({
      chainId: CHAIN,
      sheet: compileWorkSheet(text),
      inputText: text,
      newId: () => ID_DELIVER,
    })!;
    const forged = { ...graph, dispatched: true } as unknown as MinimalTaskGraph;
    expect(parseMinimalTaskGraph(forged)).toBeNull();
  });
});
