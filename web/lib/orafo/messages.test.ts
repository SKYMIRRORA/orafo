import { describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { attentionMessage, filterInbox, formatMessageWhen, messageEndInput, messageFields, messagePhase, messageWriteRecoveryRequired, messageWriteUncertain, parseMessagePendingWrite, platformMessages, readInboxMessage, readManagedMessage, sameMessageDraft, suggestMessageAction, validateMessageDraft, type InboxMessage, type MessageDraft } from "./messages";

const item: InboxMessage = {
  id: "11111111-1111-4111-8111-111111111111",
  kind: "discount",
  title: "本周九折",
  summary: "会员加购按九折",
  body: "到周日结束。",
  modelId: "",
  replacementModelId: "",
  subject: "membership",
  action: "membership",
  pinned: true,
  publishedAt: "2026-10-20T02:00:00.000Z",
  read: false,
  revision: 2,
};

function draft(patch: Partial<MessageDraft> = {}): MessageDraft {
  return { kind: "notice", title: "标题", summary: "摘要", body: "正文", modelId: "", replacementModelId: "", subject: "studio", action: "none", pinned: false, startsAt: "", endsAt: "", publish: true, ...patch };
}

describe("platform messages", () => {
  it("keeps a visible letter and drops a row without text", () => {
    expect(readInboxMessage(item)?.title).toBe("本周九折");
    expect(readInboxMessage({ ...item, body: "  " })).toBeNull();
    expect(readInboxMessage({ ...item, kind: "sale" })).toBeNull();
  });

  it("filters without reordering and names the owner-side phase", () => {
    const second = { ...item, id: "22222222-2222-4222-8222-222222222222", kind: "notice" as const, pinned: false, read: true };
    expect(filterInbox([item, second], "unread").map(row => row.id)).toEqual([item.id]);
    expect(messagePhase({ status: "published", startsAt: "2026-10-21T00:00:00.000Z", endsAt: "2026-10-22T00:00:00.000Z" }, Date.parse("2026-10-20T00:00:00.000Z"))).toBe("待发出");
    expect(messagePhase({ status: "published", endsAt: "2026-10-19T00:00:00.000Z" }, Date.parse("2026-10-20T00:00:00.000Z"))).toBe("已结束");
    const managed = readManagedMessage({ ...item, status: "draft", readCount: 0, createdAt: item.publishedAt, updatedAt: item.publishedAt, publishedAt: "" });
    expect(managed?.status).toBe("draft");
    expect(managed?.publishedAt).toBe("");
  });

  it("asks for an end on a discount and a model id on a retirement", () => {
    expect(validateMessageDraft(draft({ kind: "discount", publish: true }))).toMatch("结束时间");
    expect(validateMessageDraft(draft({ kind: "model_retire", publish: true }))).toMatch("模型编号");
    expect(validateMessageDraft(draft({ kind: "model_update", modelId: "image-01" }))).toBe("");
    expect(messageFields("model_retire").replacement).toBe(true);
    expect(messageFields("discount", "model").model).toBe(true);
    expect(messageFields("notice").model).toBe(false);
    expect(attentionMessage([{ ...item, pinned: false }, { ...item, id: "22222222-2222-4222-8222-222222222222", kind: "model_retire", read: false, pinned: false }])?.kind).toBe("model_retire");
    expect(suggestMessageAction("discount", "none")).toBe("membership");
    expect(suggestMessageAction("notice", "home")).toBe("home");
    const start = new Date("2026-10-21T12:00:00");
    expect(new Date(messageEndInput(7, start)).getTime() - start.getTime()).toBe(7 * 24 * 60 * 60 * 1000);
    expect(formatMessageWhen("2026-10-20T08:05:00.000Z", new Date("2026-10-20T09:00:00"))).toMatch(/^今天 /);
  });

  it("distinguishes an unknown write from a definite refusal", () => {
    expect(messageWriteUncertain(new OrafoApiError(0, { code: "network", message: "lost" }))).toBe(true);
    expect(messageWriteUncertain(new OrafoApiError(200, { code: "bad_response", message: "unreadable" }))).toBe(true);
    expect(messageWriteUncertain(new OrafoApiError(503, { code: "unavailable", message: "later" }))).toBe(true);
    expect(messageWriteUncertain(new OrafoApiError(409, { code: "revision_conflict", message: "changed" }))).toBe(false);
    expect(messageWriteRecoveryRequired(new OrafoApiError(409, { code: "revision_conflict", message: "changed" }))).toBe(true);
    expect(messageWriteUncertain(new OrafoApiError(403, { code: "forbidden", message: "denied" }))).toBe(false);
  });

  it("recovers only a valid original draft request and refuses a publish replay", () => {
    const pending = { kind: "create", expectedRevision: 0, clientRequestId: item.id, draft: draft({ publish: false }) };
    expect(parseMessagePendingWrite(JSON.stringify(pending))).toEqual(pending);
    expect(parseMessagePendingWrite(JSON.stringify({ ...pending, draft: draft({ publish: true }) }))).toBeNull();
    expect(parseMessagePendingWrite(JSON.stringify({ ...pending, clientRequestId: "new-request" }))).toBeNull();
    expect(parseMessagePendingWrite(JSON.stringify({ ...pending, kind: "publish", id: item.id, expectedRevision: 2 }))).not.toBeNull();
    expect(parseMessagePendingWrite(JSON.stringify({ ...pending, kind: "publish", id: "", expectedRevision: 2 }))).toBeNull();
    expect(parseMessagePendingWrite("{broken")).toBeNull();
  });

  it("compares the committed message using canonical content and exact schedule", () => {
    const input = draft({ kind: "discount", subject: "membership", action: "membership", pinned: true, modelId: "hidden-model", replacementModelId: "hidden-replacement", title: "  本周九折 ", summary: "会员加购按九折", body: "到周日结束。\r\n", startsAt: "2026-10-20T10:00:00+08:00", endsAt: "2026-10-23T02:00:00Z" });
    const saved = readManagedMessage({ ...item, status: "published", startsAt: "2026-10-20T02:00:00Z", endsAt: input.endsAt, readCount: 0, createdAt: item.publishedAt, updatedAt: item.publishedAt })!;
    expect(sameMessageDraft(saved, input)).toBe(true);
    expect(sameMessageDraft({ ...saved, startsAt: "2026-10-20T02:00:47.123Z" }, input)).toBe(true);
    expect(sameMessageDraft({ ...saved, body: "他人的新修订" }, input)).toBe(false);
    expect(sameMessageDraft({ ...saved, startsAt: "2026-10-20T02:01:00Z" }, input)).toBe(false);
  });

  it("keeps the caller request identity and reads an exact original message", async () => {
    const saved = { ...item, status: "draft", publishedAt: "", readCount: 0, createdAt: item.publishedAt, updatedAt: item.publishedAt };
    const request = vi.spyOn(api, "request").mockResolvedValue(saved);
    try {
      await platformMessages.create(draft({ publish: false }), item.id);
      expect(request).toHaveBeenNthCalledWith(1, "POST", "/messages", expect.objectContaining({ clientRequestId: item.id, publish: false }));
      await platformMessages.get(item.id);
      expect(request).toHaveBeenNthCalledWith(2, "GET", `/messages/${item.id}`);
      expect(request).toHaveBeenCalledTimes(2);
    } finally { request.mockRestore(); }
  });
});
