import { describe, expect, it } from "vitest";
import { shownError } from "./shown-error";

const fallback = "请再试一次";

describe("shownError", () => {
  it("keeps original-request recovery instructions after a transport failure", () => {
    const recovery = "原决策结果尚未确认，请保留编号并读取原任务。";
    expect(shownError(new TypeError("Failed to fetch"), recovery)).toBe(recovery);
    expect(shownError(new Error("NetworkError when attempting to fetch resource"), recovery)).toBe(recovery);
  });

  it("does not diagnose an arbitrary TypeError as a network outage", () => {
    expect(shownError(new TypeError("Cannot read properties of undefined"), fallback)).toBe(fallback);
  });

  it("keeps a short Chinese message", () => {
    expect(shownError(new Error("资源已存在，请刷新后重试"), fallback)).toBe("资源已存在，请刷新后重试");
  });

  it("returns the fallback when a Chinese message includes an address", () => {
    expect(shownError(new Error("保存没有完成 http://127.0.0.1:8790/api"), fallback)).toBe(fallback);
    expect(shownError(new Error("保存没有完成 HTTPS://example.test/path"), fallback)).toBe(fallback);
    expect(shownError(new Error("保存没有完成 LocalHost"), fallback)).toBe(fallback);
  });

  it("returns the fallback when a Chinese message includes a secret", () => {
    expect(shownError(new Error("凭证无效 token=secret"), fallback)).toBe(fallback);
    expect(shownError(new Error("凭证无效 PassWord"), fallback)).toBe(fallback);
    expect(shownError(new Error("凭证无效 Secret"), fallback)).toBe(fallback);
    expect(shownError(new Error("凭证无效 API_KEY"), fallback)).toBe(fallback);
  });

  it("returns the fallback when a Chinese message includes a Windows path", () => {
    expect(shownError(new Error("文件在 C:\\Users\\draft 里"), fallback)).toBe(fallback);
    expect(shownError(new Error("文件在 d:\\temp 里"), fallback)).toBe(fallback);
  });

  it("keeps a safe Chinese message of 160 characters and drops a longer one", () => {
    const kept = "可".repeat(160);
    expect(shownError(new Error(kept), fallback)).toBe(kept);
    expect(shownError(new Error(`${kept}多`), fallback)).toBe(fallback);
  });

  it("returns the fallback for an English-only message, an empty message, and a non-Error", () => {
    expect(shownError(new Error("save failed"), fallback)).toBe(fallback);
    expect(shownError(new Error(""), fallback)).toBe(fallback);
    expect(shownError("资源已存在，请刷新后重试", fallback)).toBe(fallback);
    expect(shownError({ message: "资源已存在，请刷新后重试" }, fallback)).toBe(fallback);
    expect(shownError(null, fallback)).toBe(fallback);
  });
});
