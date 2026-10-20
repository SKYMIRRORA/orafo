export type ProvenanceOrigin = "generated" | "upload";
export type ProvenanceSource = { origin?: ProvenanceOrigin; runId?: string };

/** Missing provenance is unknown, never evidence that a file was uploaded. */
export function provenanceSource(value: unknown): ProvenanceSource {
  if (!value || typeof value !== "object" || Array.isArray(value)) return {};
  const source = value as Record<string, unknown>;
  const identifier = (key: string) => {
    if (!Object.prototype.hasOwnProperty.call(source, key)) return undefined;
    const recorded = source[key];
    return typeof recorded === "string" && recorded.trim() ? recorded : undefined;
  };
  const runId = identifier("runId");
  if (runId) return { origin: "generated", runId };
  if (identifier("uploadSessionId")) return { origin: "upload" };
  return {};
}
