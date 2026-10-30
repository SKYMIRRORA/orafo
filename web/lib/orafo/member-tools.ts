import { z } from "zod";
import { api } from "./http";

/** Fallback equals the last known registered set; the live registry is read
 * from GET /runtime/member-tools and cached per page load. */
export const FALLBACK_MEMBER_TOOLS = [
  "project_list",
  "current_project_read",
  "current_objects_list",
  "current_object_read",
  "conversation_history_read",
  "current_runs_read",
  "sandbox_report_read",
  "sandbox_inspect",
  "image_propose",
] as const;

const memberToolSchema = z.object({
  name: z.string().min(1).max(120),
  version: z.string().min(1),
  effectClass: z.string().min(1),
  description: z.string().min(1),
}).passthrough();
const memberToolsReplySchema = z.object({ tools: z.array(memberToolSchema) }).strict();

let registry: Set<string> | null = null;
let pending: Promise<Set<string>> | null = null;

/** Load the registered member conversation tool set from the server. The
 * promise resolves to the fallback set when the endpoint is unavailable so an
 * older backend never blocks the UI; the fallback is the last known registry. */
export function loadRegisteredMemberTools(): Promise<Set<string>> {
  if (registry) return Promise.resolve(registry);
  if (!pending) {
    pending = api.request<unknown>("GET", "/runtime/member-tools").then(raw => {
      const parsed = memberToolsReplySchema.parse(raw);
      registry = new Set(parsed.tools.map(tool => tool.name));
      return registry;
    }).catch(() => {
      registry = new Set(FALLBACK_MEMBER_TOOLS);
      return registry;
    });
  }
  return pending;
}

export function registeredMemberTools(): Set<string> {
  return registry ?? new Set(FALLBACK_MEMBER_TOOLS);
}

export function memberToolRegistered(id: string): boolean {
  return registeredMemberTools().has(id);
}

/** Tests inject a registry; production leaves this unset and loads live. */
export function setMemberToolRegistryForTest(next: Set<string> | null) {
  registry = next;
  pending = null;
}
