import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(__dirname, "../..");

describe("canvas honest labels (Track A follow-on)", () => {
  it("D1-03 text studio explains live write instead of a fake send toast", () => {
    const src = readFileSync(join(root, "components/canvas/node-prompt.tsx"), "utf8");
    expect(src).toContain("没有单独的发送键");
    expect(src).not.toContain("这段文字已在节点上，输入时就会写入，无需再点发送。");
  });

  it("D3-06 asset drawer inspect action is labeled as opening the library", () => {
    const src = readFileSync(join(root, "components/canvas/canvas-asset-drawer.tsx"), "utf8");
    expect(src).toContain(">打开素材库<");
    expect(src).not.toContain(">检查素材<");
  });
});
