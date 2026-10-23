export type DirectoryTool = {
  id: string;
  name: string;
  englishName: string;
  group: string;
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

function searchable(value: string): string {
  return value.normalize("NFKC").toLowerCase().replace(new RegExp("[\\p{P}\\p{S}\\s]+", "gu"), " ").trim();
}

export function directoryMatches(tool: DirectoryTool, query: string): boolean {
  const normalized = searchable(query);
  if (!normalized) return true;
  const content = searchable([tool.name, tool.englishName, tool.summary, tool.result].join(" "));
  return normalized.split(" ").every(term => content.includes(term));
}

export function connectionState(engine?: DirectoryEngine, error?: string): DirectoryConnectionState {
  if (error?.trim()) return { kind: "unknown", label: "待核对", description: error };
  if (!engine) return { kind: "unknown", label: "待核对", description: "尚未取得当前服务的连接状态。" };
  if (!engine.available) return { kind: "unavailable", label: "未就绪", description: engine.reason || "当前服务尚未提供可用引擎。" };
  return { kind: "ready", label: engine.readyLabel || "已就绪", description: engine.description || (engine.engine ? `当前服务已确认 ${engine.engine} 可用。` : "当前服务已确认引擎可用。") };
}
