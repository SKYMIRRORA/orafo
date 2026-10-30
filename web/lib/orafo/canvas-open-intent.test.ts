import { describe, expect, it, beforeEach } from "vitest";
import { clearCanvasOpenIntent, peekCanvasOpenIntent, setCanvasOpenIntent, takeCanvasOpenIntent } from "./canvas-open-intent";

const projectA = "11111111-1111-4111-8111-111111111111";
const projectB = "22222222-2222-4222-8222-222222222222";
const card = "33333333-3333-4333-8333-333333333333";

describe("canvas-open-intent", () => {
  beforeEach(() => clearCanvasOpenIntent());

  it("stores focus/script/poster intents and only yields the matching project", () => {
    setCanvasOpenIntent({ kind: "focus", projectId: projectA, cardId: card });
    expect(peekCanvasOpenIntent()).toEqual({ kind: "focus", projectId: projectA, cardId: card });
    expect(takeCanvasOpenIntent(projectB)).toBeNull();
    expect(peekCanvasOpenIntent()?.kind).toBe("focus");
    expect(takeCanvasOpenIntent(projectA)).toEqual({ kind: "focus", projectId: projectA, cardId: card });
    expect(peekCanvasOpenIntent()).toBeNull();
    expect(takeCanvasOpenIntent(projectA)).toBeNull();
  });

  it("replaces a prior intent so only the latest button wins", () => {
    setCanvasOpenIntent({ kind: "focus", projectId: projectA, cardId: card });
    setCanvasOpenIntent({ kind: "script", projectId: projectA });
    expect(takeCanvasOpenIntent(projectA)).toEqual({ kind: "script", projectId: projectA });
    setCanvasOpenIntent({ kind: "poster", projectId: projectA, cardId: card });
    expect(takeCanvasOpenIntent(projectA)).toEqual({ kind: "poster", projectId: projectA, cardId: card });
  });
});
