import { describe, expect, it } from "vitest";
import { cancelOriginalStorageUpload, readOriginalStorageUpload, storageBytes, storageCapacity, storageUploadExpired, validateStorageUploads } from "./storage-space";
import { OrafoApiError } from "./http";
import type { LibraryUpload } from "./media-library";

describe("workspace storage accounting", () => {
  it("does not turn absent, malformed or unsafe counters into zero", () => {
    for (const value of [undefined, null, {}, { storageUsedBytes: -1 }, { storageUsedBytes: NaN }, { storageUsedBytes: Number.MAX_SAFE_INTEGER + 1 }]) {
      expect(storageCapacity(value).known).toBe(false);
      expect(storageCapacity(value).available).toBeNull();
    }
    expect(storageBytes(1)).toBe("小于 1 MiB");
    expect(storageBytes(0)).toBe("0 MiB");
    expect(storageBytes(undefined)).toBe("—");
  });
  it("accounts full reserved bytes separately and never understates overage", () => {
    const capacity = storageCapacity({ storageUsedBytes: 900, storageReservedBytes: 300, storageBytesEffective: 1000 });
    expect(capacity.total).toBe(1200);
    expect(capacity.available).toBe(0);
    expect(capacity.over).toBe(200);
    expect(capacity.percent).toBe(120);
    expect(capacity.usedPercent).toBe(90);
    expect(capacity.reservedPercent).toBe(10);
  });
  it("distinguishes a real zero limit from an unread quota without dividing by zero", () => {
    const capacity = storageCapacity({ storageUsedBytes: 0, storageReservedBytes: 12, storageBytesEffective: 0 });
    expect(capacity.known).toBe(true);
    expect(capacity.limit).toBe(0);
    expect(capacity.over).toBe(12);
    expect(capacity.percent).toBeNull();
    expect(storageCapacity().limit).toBeNull();
  });
  it("rejects precision loss when separately safe counters cannot be safely added", () => {
    const capacity = storageCapacity({ storageUsedBytes: Number.MAX_SAFE_INTEGER, storageReservedBytes: 1, storageBytesEffective: 1000 });
    expect(capacity.known).toBe(false);
    expect(capacity.total).toBeNull();
  });
});

// Independent original-session fixtures; bytes and state are controlled separately.
function upload(fields: Partial<LibraryUpload> & { expiresAt?: string } = {}): LibraryUpload {
  return { id: "original-upload", projectId: "project-one", branchId: "branch-one", name: "original-scene.png", kind: "image", mimeType: "image/png", size: 57123, sha256: "abc123", chunkSize: 8388608, state: "uploading", receivedBytes: 0, parts: [], ...fields };
}

describe("original storage upload lifecycle", () => {
  it("rejects a listing from another project or branch instead of exposing its controls", () => {
    const quota = { limits: {}, usedBytes: 0, reservedBytes: 57123, limitBytes: 1000000 };
    expect(() => validateStorageUploads({ items: [upload()], quota }, "project-two", "branch-one")).toThrow("无法核对");
    expect(() => validateStorageUploads({ items: [upload()], quota }, "project-one", "branch-two")).toThrow("无法核对");
    expect(() => validateStorageUploads({ items: [upload(), upload()], quota }, "project-one", "branch-one")).toThrow("无法核对");
  });
  it("does not mutate after a forbidden preflight read", async () => {
    let writes = 0;
    const forbidden = new OrafoApiError(403, { code: "forbidden", message: "只读身份不能取消上传" });
    await expect(cancelOriginalStorageUpload(upload(), { read: async () => { throw forbidden; }, cancel: async () => { writes++; return upload(); } })).rejects.toBe(forbidden);
    expect(writes).toBe(0);
  });
  it("rejects a changed original identity before any cancellation", async () => {
    for (const changed of [{ id: "different" }, { projectId: "different" }, { branchId: "different" }, { sha256: "different" }, { size: 5 }, { name: "different" }]) {
      let writes = 0;
      await expect(cancelOriginalStorageUpload(upload(), { read: async () => upload(changed), cancel: async () => { writes++; return upload(); } })).rejects.toThrow("原上传身份");
      expect(writes).toBe(0);
    }
  });
  it("finds a completed original without sending cancel", async () => {
    let writes = 0;
    const completed = upload({ state: "completed" });
    await expect(cancelOriginalStorageUpload(upload(), { read: async () => completed, cancel: async () => { writes++; return upload(); } })).resolves.toBe(completed);
    expect(writes).toBe(0);
  });
  it("recovers a lost cancellation response by reading the same ID once, without repeating writes", async () => {
    const ids: string[] = []; let reads = 0, writes = 0;
    const result = await cancelOriginalStorageUpload(upload(), {
      read: async id => { ids.push(id); return upload({ state: reads++ ? "cancelled" : "uploading" }); },
      cancel: async id => { ids.push(id); writes++; throw new Error("response lost"); },
    });
    expect(result.state).toBe("cancelled"); expect(reads).toBe(2); expect(writes).toBe(1);
    expect(ids).toEqual(["original-upload", "original-upload", "original-upload"]);
  });
  it("keeps checking or uploading as unconfirmed after a lost response", async () => {
    for (const state of ["checking", "uploading"] as const) {
      let writes = 0;
      await expect(cancelOriginalStorageUpload(upload(), { read: async () => upload({ state }), cancel: async () => { writes++; throw new Error("timeout"); } })).rejects.toThrow("未确认取消");
      expect(writes).toBe(1);
    }
  });
  it("does not trust a successful POST when the authoritative GET remains active", async () => {
    await expect(cancelOriginalStorageUpload(upload(), { read: async () => upload(), cancel: async () => upload({ state: "cancelled" }) })).rejects.toThrow("未确认取消");
  });
  it("keeps the original when the follow-up read fails instead of claiming released quota", async () => {
    let reads = 0;
    await expect(cancelOriginalStorageUpload(upload(), {
      read: async () => { if (reads++) throw new Error("network"); return upload(); },
      cancel: async () => upload({ state: "cancelled" }),
    })).rejects.toThrow("结果暂未确认");
  });
  it("preserves a completed result when cancellation races server-side completion", async () => {
    let reads = 0, writes = 0;
    const result = await cancelOriginalStorageUpload(upload(), {
      read: async () => upload({ state: reads++ ? "completed" : "checking" }),
      cancel: async () => { writes++; throw new Error("already registered"); },
    });
    expect(result.state).toBe("completed");
    expect(writes).toBe(1);
  });
  it("preserves a permission rejection when a read-only account can still read the active original", async () => {
    const forbidden = new OrafoApiError(403, { code: "forbidden", message: "只读身份不能取消上传" });
    let writes = 0;
    await expect(cancelOriginalStorageUpload(upload(), { read: async () => upload(), cancel: async () => { writes++; throw forbidden; } })).rejects.toBe(forbidden);
    expect(writes).toBe(1);
  });
  it("does not act on expired sessions and distinguishes unknown expiry", async () => {
    const expired = upload({ expiresAt: "2000-01-01T00:00:00Z" });
    expect(storageUploadExpired(expired)).toBe(true);
    expect(storageUploadExpired(upload({ expiresAt: "not-a-date" }))).toBe(false);
    let writes = 0;
    await cancelOriginalStorageUpload(expired, { read: async () => expired, cancel: async () => { writes++; return expired; } });
    expect(writes).toBe(0);
  });
  it("requires immutable original attributes when recovering a read", async () => {
    await expect(readOriginalStorageUpload(upload(), { read: async () => upload({ kind: "video" }) })).rejects.toThrow("原上传身份");
  });
});
