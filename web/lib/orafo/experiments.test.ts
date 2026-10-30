import { describe, expect, it } from "vitest";
import { ExperimentsClient, parseExperimentDetail, parseExperimentList, experimentListURL, experimentDetailURL, experimentResultURL } from "./experiments";

const id = "11111111-1111-4111-8111-111111111111";
const summary = {
  id, planId: "plan-1", revision: 3, stopped: false, question: "哪份方案更清楚", rubric: "事实、顺序、歧义",
  baselineRevision: "12", candidateRevision: "13", requestLimit: 20, outputTokenLimit: 4000,
  costStatus: "quoted", counts: { completed: 2, queued: 1 }, createdAt: "2026-10-30T02:00:00Z",
};

describe("experiment workbench client", () => {
  it("parses the experiment list and rejects malformed rows", () => {
    const rows = parseExperimentList({ experiments: [summary] });
    expect(rows).toHaveLength(1);
    expect(rows[0].counts.completed).toBe(2);
    expect(() => parseExperimentList({ experiments: [{ ...summary, id: "bad" }] })).toThrow();
    expect(() => parseExperimentList({ experiments: [{ ...summary, counts: null }] })).toThrow();
  });

  it("parses detail with inputs, repetitions and reviews", () => {
    const detail = parseExperimentDetail({ ...summary, inputs: [{ id: "case-1" }], repetitions: 2, reviews: [id] });
    expect(detail.repetitions).toBe(2);
    expect(detail.reviews).toEqual([id]);
    expect(detail.inputs).toHaveLength(1);
  });

  it("builds the exact runtime URLs", () => {
    expect(experimentListURL(id)).toBe(`/runtime/experiments?projectId=${id}`);
    expect(experimentDetailURL(id, id)).toBe(`/runtime/experiments/${id}?projectId=${id}`);
    expect(experimentResultURL(id, id, "A", id)).toBe(`/runtime/experiments/${id}/reviews/${id}/outputs/A/file?projectId=${id}`);
  });

  it("lists, reads and stops through the runtime api", async () => {
    const calls: string[] = [];
    const http = {
      request: async <T,>(method: string, path: string, body?: unknown): Promise<T> => {
        calls.push(`${method} ${path}`);
        if (path === experimentListURL(id)) return { experiments: [summary] } as T;
        if (path === experimentDetailURL(id, id)) return { ...summary, inputs: [], reviews: [] } as T;
        if (method === "POST" && path === "/runtime/experiments/stop") { expect(body).toEqual({ commandId: "c", projectId: id, experimentId: id, expectedRevision: 3 }); return {} as T; }
        throw new Error(`unexpected ${method} ${path}`);
      },
    };
    const client = new ExperimentsClient(http);
    expect((await client.list(id))[0].id).toBe(id);
    expect((await client.detail(id, id)).reviews).toEqual([]);
    await client.stop({ commandId: "c", projectId: id, experimentId: id, expectedRevision: 3 });
    expect(calls).toContain(`POST /runtime/experiments/stop`);
  });
});
