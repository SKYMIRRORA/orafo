import { randomFillSync } from "node:crypto";
import { describe, expect, it, vi } from "vitest";
import { installBrowserRandomUUID } from "./browser-crypto";

describe("browser UUID compatibility", () => {
  it("preserves the native implementation without touching the random source", () => {
    const source = { randomUUID: vi.fn(() => "native-id"), getRandomValues: vi.fn() };
    const native = source.randomUUID;
    installBrowserRandomUUID(source);
    expect(source.randomUUID).toBe(native);
    expect(source.randomUUID()).toBe("native-id");
    expect(source.getRandomValues).not.toHaveBeenCalled();
  });

  it.each([
    [0x00, "00000000-0000-4000-8000-000000000000"],
    [0xff, "ffffffff-ffff-4fff-bfff-ffffffffffff"],
  ])("sets the UUID version and variant for random bytes %i", (byte, expected) => {
    const source: Parameters<typeof installBrowserRandomUUID>[0] = {
      getRandomValues(bytes) {
        expect(this).toBe(source);
        expect(bytes).toHaveLength(16);
        bytes.fill(byte);
        return bytes;
      },
    };
    installBrowserRandomUUID(source);
    expect(source.randomUUID!()).toBe(expected);
  });

  it("draws fresh secure randomness for every UUID and remains stable on repeated installation", () => {
    const source: Parameters<typeof installBrowserRandomUUID>[0] = {
      getRandomValues: vi.fn(bytes => randomFillSync(bytes)),
    };
    installBrowserRandomUUID(source);
    const installed = source.randomUUID;
    installBrowserRandomUUID(source);
    expect(source.randomUUID).toBe(installed);
    const ids = Array.from({ length: 128 }, () => source.randomUUID!());
    expect(new Set(ids).size).toBe(ids.length);
    expect(ids.every(id => /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(id))).toBe(true);
    expect(source.getRandomValues).toHaveBeenCalledTimes(ids.length);
  });

  it("fails closed without a secure random source", () => {
    expect(() => installBrowserRandomUUID(undefined)).toThrow("浏览器缺少安全随机数能力");
    const source = {};
    expect(() => installBrowserRandomUUID(source)).toThrow("浏览器缺少安全随机数能力");
    expect(source).not.toHaveProperty("randomUUID");
  });

  it("propagates a random-source failure without returning an ID", () => {
    const source: Parameters<typeof installBrowserRandomUUID>[0] = {
      getRandomValues: () => { throw new Error("random source failed"); },
    };
    installBrowserRandomUUID(source);
    expect(() => source.randomUUID!()).toThrow("random source failed");
  });
});
