import { describe, expect, it } from "vitest";
import { filterInbox, formatMessageWhen, messagePhase, readInboxMessage, readManagedMessage, validateMessageDraft, type InboxMessage, type MessageDraft } from "./messages";

const item: InboxMessage = {
  id: "11111111-1111-4111-8111-111111111111",
  kind: "discount",
  title: "本周九折",
  summary: "会员加购按九折",
  body: "到周日结束。",
  modelId: "",
  action: "membership",
  pinned: true,
  publishedAt: "2026-10-20T02:00:00.000Z",
  read: false,
  revision: 2,
};

function draft(patch: Partial<MessageDraft> = {}): MessageDraft {
  return { kind: "notice", title: "标题", summary: "摘要", body: "正文", modelId: "", action: "none", pinned: false, startsAt: "", endsAt: "", publish: true, ...patch };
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
    expect(formatMessageWhen("2026-10-20T08:05:00.000Z", new Date("2026-10-20T09:00:00"))).toMatch(/^今天 /);
  });
});
