import { z } from "zod";
import { api, type Http } from "./http";

const uuid = z.string().uuid();
const countMap = z.record(z.string(), z.number().int());

export const experimentSummarySchema = z.object({
  id: uuid,
  planId: z.string().min(1),
  revision: z.number().int().positive(),
  stopped: z.boolean(),
  question: z.string(),
  rubric: z.string(),
  baselineRevision: z.string(),
  candidateRevision: z.string(),
  requestLimit: z.number().int(),
  outputTokenLimit: z.number().int(),
  costStatus: z.string(),
  counts: countMap,
  createdAt: z.string(),
}).passthrough();
export const experimentListSchema = z.object({ experiments: z.array(experimentSummarySchema) }).strict();
export const experimentDetailSchema = experimentSummarySchema.extend({
  inputs: z.array(z.unknown()),
  repetitions: z.number().int().min(1).optional(),
  reviews: z.array(z.string()),
}).passthrough();

export type ExperimentSummary = z.infer<typeof experimentSummarySchema>;
export type ExperimentDetail = z.infer<typeof experimentDetailSchema>;

export function parseExperimentList(raw: unknown): ExperimentSummary[] {
  return experimentListSchema.parse(raw).experiments;
}
export function parseExperimentDetail(raw: unknown): ExperimentDetail {
  return experimentDetailSchema.parse(raw);
}
export const experimentListURL = (projectId: string) => `/runtime/experiments?projectId=${encodeURIComponent(projectId)}`;
export const experimentDetailURL = (experimentId: string, projectId: string) => `/runtime/experiments/${experimentId}?projectId=${encodeURIComponent(projectId)}`;
export const experimentReceiptURL = (commandId: string, projectId: string) => `/runtime/experiments/commands/${encodeURIComponent(commandId)}?projectId=${encodeURIComponent(projectId)}`;
export const experimentResultURL = (experimentId: string, reviewId: string, label: "A" | "B", projectId: string) => `/runtime/experiments/${experimentId}/reviews/${reviewId}/outputs/${label}/file?projectId=${encodeURIComponent(projectId)}`;

/** Read-mostly experiment workbench client. Prepare/accept/review commands stay
 * behind the original developer workflows; this surface lists, reads details,
 * queries original command receipts and requests an explicit stop. */
export class ExperimentsClient {
  constructor(private readonly http: Pick<Http, "request"> = api) {}
  async list(projectId: string): Promise<ExperimentSummary[]> {
    return parseExperimentList(await this.http.request("GET", experimentListURL(projectId)));
  }
  async detail(experimentId: string, projectId: string): Promise<ExperimentDetail> {
    return parseExperimentDetail(await this.http.request("GET", experimentDetailURL(experimentId, projectId)));
  }
  async receipt(commandId: string, projectId: string): Promise<unknown> {
    return await this.http.request("GET", experimentReceiptURL(commandId, projectId));
  }
  async stop(input: { commandId: string; projectId: string; experimentId: string; expectedRevision: number }): Promise<unknown> {
    return await this.http.request("POST", "/runtime/experiments/stop", input);
  }
  async downloadResult(experimentId: string, reviewId: string, label: "A" | "B", projectId: string): Promise<unknown> {
    return await this.http.request("GET", experimentResultURL(experimentId, reviewId, label, projectId));
  }
}
