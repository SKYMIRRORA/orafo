/** Honest in-repo gates for paid / GPU / shared infra this batch cannot ship. */
export type ExternalCapabilityId = "minimax-paid" | "musetalk-gpu" | "shared-deploy";

export type ExternalCapabilityGate = {
  id: ExternalCapabilityId;
  /** Always false in-repo until real keys / GPU / shared host exist outside this batch. */
  available: false;
  reason: string;
  handoff: string;
};

export const EXTERNAL_CAPABILITY_HANDOFF = "docs/ops/external-capability-gates.md";

export const EXTERNAL_CAPABILITY_GATES: Record<ExternalCapabilityId, ExternalCapabilityGate> = {
  "minimax-paid": {
    id: "minimax-paid",
    available: false,
    reason: "付费 MiniMax 通道需要已签约密钥与计费合同；本仓库批次不写入密钥，也不假称通道已开通。",
    handoff: EXTERNAL_CAPABILITY_HANDOFF,
  },
  "musetalk-gpu": {
    id: "musetalk-gpu",
    available: false,
    reason: "MuseTalk 口型需要 GPU 主机与模型权重；无硬件时引擎保持未就绪，不以模拟就绪顶替。",
    handoff: EXTERNAL_CAPABILITY_HANDOFF,
  },
  "shared-deploy": {
    id: "shared-deploy",
    available: false,
    reason: "共享部署依赖运维环境、密钥与共用主机供给，超出本仓库可诚实交付范围。",
    handoff: EXTERNAL_CAPABILITY_HANDOFF,
  },
};

export function externalCapabilityGate(id: ExternalCapabilityId): ExternalCapabilityGate {
  return EXTERNAL_CAPABILITY_GATES[id];
}

export function externalCapabilityUnavailableNote(id: ExternalCapabilityId): string {
  return EXTERNAL_CAPABILITY_GATES[id].reason;
}

export function allExternalCapabilityGates(): ExternalCapabilityGate[] {
  return Object.values(EXTERNAL_CAPABILITY_GATES);
}
