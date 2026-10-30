import { z } from "zod";
import { api, type Http } from "./http";

const projectSchema = z.object({
  id: z.string().uuid(),
  name: z.string().min(1).max(200),
  defaultBranchId: z.string().uuid().optional(),
  status: z.string().optional(),
}).passthrough();
const projectsReplySchema = z.object({ projects: z.array(projectSchema) }).strict();
const branchSchema = z.object({ id: z.string().uuid(), name: z.string().min(1).max(200) }).passthrough();
const branchesReplySchema = z.object({ items: z.array(branchSchema) }).strict();

export type TeamScopeProject = z.infer<typeof projectSchema>;
export type TeamScopeBranch = z.infer<typeof branchSchema>;

export function parseTeamScopeProjects(raw: unknown): TeamScopeProject[] {
  return projectsReplySchema.parse(raw).projects.filter(project => project.status !== "archived");
}
export function parseTeamScopeBranches(raw: unknown): TeamScopeBranch[] {
  return branchesReplySchema.parse(raw).items;
}

export async function loadTeamScopeProjects(http: Pick<Http, "request"> = api): Promise<TeamScopeProject[]> {
  return parseTeamScopeProjects(await http.request("GET", "/projects"));
}
export async function loadTeamScopeBranches(projectId: string, http: Pick<Http, "request"> = api): Promise<TeamScopeBranch[]> {
  return parseTeamScopeBranches(await http.request("GET", `/projects/${projectId}/branches`));
}
