import { afterEach, describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import {
  buildCreationP1FDeepLink,
  buildProjectsTaskDeepLink,
  creationP1FAssociationStorageKey,
  creationP1FDecisionsParked,
  creationP1FMissingIsNotFakeLink,
  hashPathOnly,
  isNonEmptyTaskId,
  parseHashQuery,
  readCreationP1FAssociation,
  resolveCreationP1FHandoffForChain,
  resolveCreationP1FReadonlyHandoff,
  taskIdFromAgentDeepLink,
  writeCreationP1FAssociation,
  type StorageLike,
} from "./creation-p1f-readonly-handoff";

const CHAIN = "a1b2c3d4-e5f6-7890-abcd-ef1234567890";
const TASK = "bot-demo-1-task-demo-1";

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
    removeItem(key: string) {
      delete store[key];
    },
  };
}

afterEach(() => {
  try {
    localStorage?.removeItem(creationP1FAssociationStorageKey());
  } catch {
    /* ignore */
  }
});

describe("deep link contract (consume P1-F openInAgent / projects?taskId)", () => {
  it("builds #projects?taskId= and prefers openInAgent when task-scoped", () => {
    expect(buildProjectsTaskDeepLink(TASK)).toBe(`#projects?taskId=${encodeURIComponent(TASK)}`);
    expect(buildProjectsTaskDeepLink("  ")).toBe("");
    expect(
      buildCreationP1FDeepLink({ openInAgent: `#projects?taskId=${encodeURIComponent(TASK)}` }),
    ).toBe(`#projects?taskId=${encodeURIComponent(TASK)}`);
    expect(buildCreationP1FDeepLink({ taskId: TASK })).toBe(`#projects?taskId=${encodeURIComponent(TASK)}`);
    expect(buildCreationP1FDeepLink({ openInAgent: "projects?taskId=x" })).toBe("#projects?taskId=x");
  });

  it("parses hash path/query the same way as bot-agent-crosslink", () => {
    expect(hashPathOnly("#projects?taskId=t1")).toBe("projects");
    expect(taskIdFromAgentDeepLink("#projects?taskId=task-9&mockAgentComplete=1")).toBe("task-9");
    expect(parseHashQuery("#projects?taskId=a").get("taskId")).toBe("a");
    expect(isNonEmptyTaskId(TASK)).toBe(true);
    expect(isNonEmptyTaskId("  ")).toBe(false);
  });
});

describe("resolveCreationP1FReadonlyHandoff — real link only; no guess-match", () => {
  it("links when taskId or task-scoped openInAgent exists", () => {
    const byId = resolveCreationP1FReadonlyHandoff({ taskId: TASK, resultRef: "local:mock-result:x" });
    expect(byId.kind).toBe("linked");
    if (byId.kind === "linked") {
      expect(byId.href).toBe(`#projects?taskId=${encodeURIComponent(TASK)}`);
      expect(byId.taskId).toBe(TASK);
      expect(byId.resultRef).toBe("local:mock-result:x");
    }
    const byOpen = resolveCreationP1FReadonlyHandoff({
      openInAgent: `#projects?taskId=${encodeURIComponent(TASK)}`,
    });
    expect(byOpen.kind).toBe("linked");
  });

  it("missing when no association — missing ≠ fake link", () => {
    const miss = resolveCreationP1FReadonlyHandoff(undefined);
    expect(miss.kind).toBe("missing");
    expect(miss.href).toBeNull();
    expect(miss.message).toContain("不会伪造链接");
    expect(miss.message).toContain("不是审批决定");
    expect(creationP1FMissingIsNotFakeLink()).toBe(true);
  });

  it("not-wired when openInAgent lacks taskId — no pretend wire", () => {
    const nw = resolveCreationP1FReadonlyHandoff({ openInAgent: "#projects" });
    expect(nw.kind).toBe("not-wired");
    expect(nw.href).toBeNull();
    expect(nw.message).toContain("未带 taskId");
    expect(nw.message).toContain("不会伪造链接");
  });

  it("never uses chainId as taskId (no guess-matching unrelated ids)", () => {
    const handoff = resolveCreationP1FReadonlyHandoff(null, { chainId: CHAIN });
    expect(handoff.kind).toBe("missing");
    expect(handoff.href).toBeNull();
    expect(buildCreationP1FDeepLink({ taskId: CHAIN })).toBe(
      `#projects?taskId=${encodeURIComponent(CHAIN)}`,
    ); // only when caller EXPLICITLY passes chainId as taskId — resolveForChain must not
    const forChain = resolveCreationP1FHandoffForChain(CHAIN, memoryStorage());
    expect(forChain.kind).toBe("missing");
    expect(forChain.href).toBeNull();
  });
});

describe("explicit association store", () => {
  it("writes real association and reads it back; refuses empty / not-wired", () => {
    const storage = memoryStorage();
    const bad = writeCreationP1FAssociation(CHAIN, {}, storage);
    expect(bad.ok).toBe(false);
    const nw = writeCreationP1FAssociation(CHAIN, { openInAgent: "#projects" }, storage);
    expect(nw.ok).toBe(false);
    const ok = writeCreationP1FAssociation(
      CHAIN,
      { taskId: TASK, resultRef: "local:mock-result:1" },
      storage,
    );
    expect(ok.ok).toBe(true);
    const read = readCreationP1FAssociation(CHAIN, storage);
    expect(read?.taskId).toBe(TASK);
    expect(read?.resultRef).toBe("local:mock-result:1");
    const handoff = resolveCreationP1FHandoffForChain(CHAIN, storage);
    expect(handoff.kind).toBe("linked");
    if (handoff.kind === "linked") {
      expect(handoff.href).toBe(`#projects?taskId=${encodeURIComponent(TASK)}`);
    }
  });
});

describe("decisions PARK + wiring", () => {
  it("parks accept/reject / Decision surface", () => {
    expect(creationP1FDecisionsParked()).toBe(true);
    const src = readFileSync(new URL("./creation-p1f-readonly-handoff.ts", import.meta.url), "utf8");
    expect(src).toContain("read-only");
    // No decision send / approve API surface — comments may name the park.
    expect(src).not.toMatch(/export function (accept|reject|approve|sendDecision)/i);
    expect(src).not.toMatch(/BOT_ACCEPT_REJECT|applyAccept|applyReject|G04Decision/);
  });

  it("wires PAW read-only handoff and page hash query strip for #projects?taskId=", () => {
    const paw = readFileSync(new URL("../../components/assistant/personal-agent-workspace.tsx", import.meta.url), "utf8");
    expect(paw).toContain("creation-p1f-readonly-handoff");
    expect(paw).toContain("resolveCreationP1FHandoffForChain");
    expect(paw).toContain("data-p1f-handoff");
    // must not wire accept/reject decision UI from this tip
    expect(paw).not.toMatch(/bot-accept-reject|creationP1FAccept|sendDecision/);

    const page = readFileSync(new URL("../../app/page.tsx", import.meta.url), "utf8");
    expect(page).toMatch(/hashRaw.*indexOf\('\?'\)|hashQ>=0\?hashRaw\.slice/);
  });
});
