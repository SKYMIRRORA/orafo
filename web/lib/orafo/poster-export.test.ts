import { describe, expect, it } from "vitest";
import { posterExportFile, posterPageOrder } from "./poster-export";

describe("posterExportFile", () => {
  it("returns one png for a single page and a zip of 01.png onward for two or more", () => {
    expect(posterExportFile(1)).toEqual({ kind: "png", filename: "01.png" });
    const zip = posterExportFile(2);
    expect(zip).toEqual({ kind: "zip", filename: "图文.zip", entries: ["01.png", "02.png"] });
    expect(posterExportFile(9)).toMatchObject({
      kind: "zip",
      entries: ["01.png", "02.png", "03.png", "04.png", "05.png", "06.png", "07.png", "08.png", "09.png"],
    });
    expect(() => posterExportFile(0)).toThrow("没有可导出的页面");
  });

  it("orders pages by board position, then title", () => {
    const pages = [
      { id: "right", title: "b", position: { x: 10, y: 0 } },
      { id: "left", title: "a", position: { x: 0, y: 0 } },
      { id: "lower", title: "a", position: { x: 0, y: 20 } },
      { id: "tie", title: "c", position: { x: 0, y: 0 } },
    ];
    expect(posterPageOrder(pages).map((page) => page.id)).toEqual(["left", "tie", "right", "lower"]);
  });
});
