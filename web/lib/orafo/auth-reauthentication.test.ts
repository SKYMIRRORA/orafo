import { createElement, type ReactNode, type RefObject } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";

const boundary = vi.hoisted(() => ({ root: {} as Record<string, unknown>, content: {} as Record<string, unknown> }));
vi.mock("@/components/ui/dialog", async () => {
  const { createElement } = await import("react");
  return {
    Dialog: (props: Record<string, unknown> & { children: ReactNode }) => { boundary.root = props; return props.children; },
    DialogContent: (props: Record<string, unknown> & { children: ReactNode }) => { boundary.content = props; return createElement("section", { "data-test-content": true }, props.children); },
    DialogTitle: ({ children }: { children: ReactNode }) => createElement("h2", null, children),
    DialogDescription: ({ children }: { children: ReactNode }) => createElement("p", null, children),
  };
});

import { SessionReauthentication } from "@/components/auth-gate";

describe("expired-session modal boundary (browser focus stacking is checked separately)", () => {
  beforeEach(() => { boundary.root = {}; boundary.content = {}; });

  it("uses the modal primitive above an existing editor and cannot be dismissed without login", () => {
    const onDone = vi.fn();
    const html = renderToStaticMarkup(createElement(SessionReauthentication, { onDone }));
    expect(boundary.root.open).toBe(true);
    expect(boundary.root.modal).toBe(true);
    expect(boundary.content.showCloseButton).toBe(false);
    expect(boundary.content.overlayClassName).toContain("z-[200]");
    expect((boundary.content.style as { zIndex: number }).zIndex).toBeGreaterThan(200);
    expect(html).toContain("重新登录");
    expect(html).toContain("未保存的修改会保留");
    expect(html.toLowerCase()).toContain('autocomplete="username"');
    expect(html.toLowerCase()).toContain('autocomplete="current-password"');
    expect(html).not.toContain('role="tablist"');
    expect(html).not.toContain("注册新账号");
    expect(html).not.toContain("邀请码");
    for (const name of ["onEscapeKeyDown", "onInteractOutside"]) {
      const event = { preventDefault: vi.fn() };
      (boundary.content[name] as (value: { preventDefault: () => void }) => void)(event);
      expect(event.preventDefault).toHaveBeenCalledOnce();
    }
    expect(onDone).not.toHaveBeenCalled();
  });

  it("moves initial focus to the login field rather than the covered production dialog", () => {
    renderToStaticMarkup(createElement(SessionReauthentication, { onDone: vi.fn() }));
    const focus = vi.fn();
    const querySelector = vi.fn().mockReturnValue({ focus });
    (boundary.content.ref as RefObject<unknown>).current = { querySelector };
    const event = { preventDefault: vi.fn() };
    (boundary.content.onOpenAutoFocus as (value: { preventDefault: () => void }) => void)(event);
    expect(event.preventDefault).toHaveBeenCalledOnce();
    expect(querySelector).toHaveBeenCalledWith('input[autocomplete="username"]');
    expect(focus).toHaveBeenCalledOnce();
  });

  it("overrides Radix's empty-trigger close autofocus even when no browser document is available", () => {
    renderToStaticMarkup(createElement(SessionReauthentication, { onDone: vi.fn() }));
    const event = { preventDefault: vi.fn() };
    (boundary.content.onCloseAutoFocus as (value: { preventDefault: () => void }) => void)(event);
    expect(event.preventDefault).toHaveBeenCalledOnce();
  });

  it("keeps project children in the same provider branch when only the reauthentication layer is added", () => {
    const source = readFileSync(new URL("../../components/auth-gate.tsx", import.meta.url), "utf8");
    const retainedBranch = source.slice(source.indexOf('if (phase.kind === "ready" || phase.kind === "expired")'), source.indexOf('<main className="auth-screen">'));
    expect(retainedBranch.match(/\{children\}/g)).toHaveLength(1);
    expect(retainedBranch.indexOf("{children}")).toBeLessThan(retainedBranch.indexOf("<SessionReauthentication"));
    expect(retainedBranch).not.toContain("auth-overlay");
  });
});
