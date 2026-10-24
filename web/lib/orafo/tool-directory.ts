import { resourceMatches } from "./resource-tags";

export type DirectoryTool = {
  id: string;
  name: string;
  englishName: string;
  group: string;
  /** Discovery metadata only; connection and execution state come from their original receipts. */
  tags?: readonly string[];
  summary: string;
  result: string;
  steps: readonly string[];
  boundaries: readonly string[];
  entryHint?: string;
  disabledReason?: string;
  connectionName?: string;
  connectionKind?: string;
};

export type DirectoryEngine = {
  id: string;
  available: boolean;
  reason: string;
  engine: string;
  readyLabel?: string;
  description?: string;
};

export type DirectoryConnectionState = {
  kind: "ready" | "unavailable" | "unknown";
  label: string;
  description: string;
};

// The live directory may include these browser-only utilities before their
// catalog source reaches this checkout. Labels add no processing capability.
const localUtilityTags: Readonly<Record<string, readonly string[]>> = {
  "utility-text-chunk": ["文本处理", "分块"],
  "utility-json-extract": ["数据处理", "JSON"],
  "utility-regex-extract": ["文本处理", "正则"],
  "utility-math": ["数学计算"],
  "utility-chart": ["数据处理", "图表"],
  "utility-qrcode": ["二维码", "本机处理"],
};

export function directoryTags(tool: Pick<DirectoryTool, "id" | "tags">): readonly string[] {
  return tool.tags ?? (Object.hasOwn(localUtilityTags, tool.id) ? localUtilityTags[tool.id] : []);
}

export function directoryMatches(tool: DirectoryTool, query: string): boolean {
  return resourceMatches([tool.name, tool.englishName, tool.summary, tool.result, ...directoryTags(tool)], query);
}

export function connectionState(engine?: DirectoryEngine, error?: string): DirectoryConnectionState {
  if (error?.trim()) return { kind: "unknown", label: "待核对", description: error };
  if (!engine) return { kind: "unknown", label: "待核对", description: "尚未取得当前服务的连接状态。" };
  if (!engine.available) return { kind: "unavailable", label: "未就绪", description: engine.reason || "当前服务尚未提供可用引擎。" };
  return { kind: "ready", label: engine.readyLabel || "已就绪", description: engine.description || (engine.engine ? `当前服务已确认 ${engine.engine} 可用。` : "当前服务已确认引擎可用。") };
}
