import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { FilmFixtureStateSelect } from "@/components/canvas/film-fixture-state-select";

describe("outdated scene fixture state editing", () => {
  it("keeps the exact outdated value selected with a readable diagnostic, never selects a new state by index", () => {
    const onChange = vi.fn();
    const html = renderToStaticMarkup(createElement(FilmFixtureStateSelect, { label: "壁灯", value: "灭", allowedStates: ["灭，灯芯冷蓝暗色无亮点", "亮，灯芯暖黄发光"], onChange }));
    expect(html).toContain('aria-invalid="true"');
    expect(html).toContain('<option value="灭" disabled="" selected="">已过期：灭（请明确重新选择）</option>');
    expect(html).toContain('<option value="灭，灯芯冷蓝暗色无亮点">');
    expect(html).toContain("不会自动替换");
    expect(onChange).not.toHaveBeenCalled();
  });
  it("preserves a valid exact choice without an outdated-state warning", () => {
    const html = renderToStaticMarkup(createElement(FilmFixtureStateSelect, { label: "壁灯", value: "灭", allowedStates: ["亮", "灭"], onChange: vi.fn() }));
    expect(html).toContain('<option value="灭" selected="">灭</option>');
    expect(html).not.toContain("已过期");
    expect(html).not.toContain('aria-invalid="true"');
  });
});
