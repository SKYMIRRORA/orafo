import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it, vi } from "vitest";
import { PersonalControlDialog } from "@/components/personal-controls";
import { DEFAULT_ACCOUNT_CONTROLS } from "./account-controls";

vi.mock("@/components/ui/dialog", () => ({
  Dialog: ({ children, open }: { children?: unknown; open?: boolean }) => (open ? children : null),
  DialogContent: ({ children }: { children?: unknown }) => createElement("div", { role: "dialog" }, children),
  DialogTitle: ({ children }: { children?: unknown }) => createElement("h2", null, children),
  DialogDescription: ({ children }: { children?: unknown }) => createElement("p", null, children),
}));

vi.mock("@/lib/orafo/use-account-controls", () => ({
  useAccountControls: () => ({
    controls: DEFAULT_ACCOUNT_CONTROLS,
    client: null,
    state: { value: DEFAULT_ACCOUNT_CONTROLS, revision: 0, phase: "ready", message: "", pending: null, dirty: false, hasConflict: false },
    scopeKey: "test",
    captureCurrent: () => () => {},
    retire: () => {},
  }),
}));

vi.mock("@/lib/orafo/use-editor-draft", () => ({
  useEditorDraft: () => ({ snapshot: { value: null }, client: { setValue: () => {} } }),
}));

vi.mock("@/components/account-controls-status", () => ({
  AccountControlsStatus: () => null,
}));

describe("A28-N04 personal-control close accessible name", () => {
  it("computes honest close name for the dismiss control; not 完成/保存/删除", () => {
    const html = renderToStaticMarkup(createElement(PersonalControlDialog, { panel: "order", onClose: vi.fn() }));
    expect(html).toMatch(/<button type="button" aria-label="关闭"[^>]*>关闭<\/button>/);
    const button = html.match(/<button type="button" aria-label="关闭"[^>]*>关闭<\/button>/)?.[0] ?? "";
    const aria = button.match(/aria-label="([^"]*)"/)?.[1];
    expect(aria).toBe("关闭");
    expect(aria).not.toMatch(/完成|保存|删除|确认|提交/);
    expect(html).not.toContain(">完成</button>");
  });

  it("source pin: close-only handler stays paired with 关闭", () => {
    const src = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "../../components/personal-controls.tsx"), "utf8");
    expect(src).toContain('<button type="button" aria-label="关闭" onClick={close}>关闭</button>');
    expect(src).not.toContain("onClick={close}>完成</button>");
    expect(src).toContain("const close=()=>{");
    expect(src).toContain("onClose();");
  });
});
