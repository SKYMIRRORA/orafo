import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { NodeMovementControl } from "@/components/canvas/node-prompt";

describe("real node motion control preserves authoring state on mount", () => {
  it.each(["按描述", "横向移动", "用户已有的斜向推镜"])("displays %s without silently writing a default", movement => {
    const change = vi.fn();
    const html = renderToStaticMarkup(createElement(NodeMovementControl, { movement, onMovement: change }));
    expect(html).toContain('aria-label="镜头运动"');
    expect(html).toContain(movement);
    expect(change).not.toHaveBeenCalled();
  });
});
