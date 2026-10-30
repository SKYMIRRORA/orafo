import { describe, expect, it } from "vitest";
import {
  EXTERNAL_CAPABILITY_GATES,
  EXTERNAL_CAPABILITY_HANDOFF,
  allExternalCapabilityGates,
  externalCapabilityGate,
  externalCapabilityUnavailableNote,
} from "./external-capability-gates";

describe("external capability honesty gates (MiniMax / MuseTalk / shared deploy)", () => {
  it("marks paid MiniMax, MuseTalk GPU, and shared deploy unavailable without claiming ship", () => {
    for (const gate of allExternalCapabilityGates()) {
      expect(gate.available).toBe(false);
      expect(gate.reason.length).toBeGreaterThan(20);
      expect(gate.handoff).toBe(EXTERNAL_CAPABILITY_HANDOFF);
      expect(gate.reason).not.toMatch(/已经接通|已经部署|现已可用|可用（模拟）/);
      expect(gate.reason).toMatch(/不写入密钥|不以模拟就绪|超出本仓库/);
    }
    expect(externalCapabilityGate("minimax-paid").reason).toContain("密钥");
    expect(externalCapabilityGate("musetalk-gpu").reason).toContain("GPU");
    expect(externalCapabilityGate("shared-deploy").reason).toContain("共享部署");
    expect(Object.keys(EXTERNAL_CAPABILITY_GATES).sort()).toEqual([
      "minimax-paid",
      "musetalk-gpu",
      "shared-deploy",
    ]);
  });

  it("exposes stable unavailable notes for surface footnotes", () => {
    expect(externalCapabilityUnavailableNote("musetalk-gpu")).toBe(
      EXTERNAL_CAPABILITY_GATES["musetalk-gpu"].reason,
    );
  });
});
