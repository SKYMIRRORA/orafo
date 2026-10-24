import { createElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { AssetUseEditor } from "@/components/canvas/asset-use-editor";
import { ProjectAssetReferenceAction } from "@/components/canvas/workspace-assets";
import { ids, snapshotFixture } from "./fixtures";
import { api } from "./http";
import { libraryAssetSourceProject } from "./media-library";

vi.mock("@/components/auth-gate", () => ({ useSession: () => ({ session: { user: { id: ids.char1 }, workspace: { id: ids.char2 } } }) }));
vi.mock("@/components/ui/dialog", () => {
  const wrapper = ({ children }: { children?: ReactNode }) => createElement("div", null, children);
  return { Dialog: wrapper, DialogContent: wrapper, DialogDescription: wrapper, DialogHeader: wrapper, DialogTitle: wrapper };
});
vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn() } }));

describe("foreign original material controls", () => {
  it("disables the actual foreign global-reference control while retaining local binding and foreign removal", () => {
    const props = { asset: { id: ids.take, cardId: ids.shot1, assetId: ids.asset, title: "原著信封", kind: "prop" as const, media: "image" as const, url: "/original", adopted: true }, projectId: ids.project, referenced: false, onToggle: vi.fn() };
    const foreign = renderToStaticMarkup(createElement(ProjectAssetReferenceAction, { ...props, sourceProjectId: ids.hidden }));
    expect(foreign).toContain('disabled="">设为项目参考');
    const local = renderToStaticMarkup(createElement(ProjectAssetReferenceAction, { ...props, sourceProjectId: ids.project }));
    expect(local).not.toContain("disabled"); expect(local).toContain("设为项目参考");
    const removal = renderToStaticMarkup(createElement(ProjectAssetReferenceAction, { ...props, sourceProjectId: ids.hidden, referenced: true }));
    expect(removal).not.toContain("disabled"); expect(removal).toContain("解除此原件的项目参考");
  });
  it("opens actual parent ownership as a notice with no child use-record form or request", () => {
    const html = renderToStaticMarkup(createElement(AssetUseEditor, { projectId: ids.project, branchId: ids.branch, asset: { id: ids.asset, name: "原著信封", projectId: ids.hidden }, onClose: vi.fn(), onSaved: vi.fn() }));
    expect(html).toContain("本集不能修改原著原件的许可");
    expect(html).toContain(`href="#editor/${ids.hidden}"`);
    expect(html).toContain("打开原著项目核对使用条件");
    expect(html).not.toContain("保存使用条件"); expect(html).not.toContain("<form");
    expect(api.request).not.toHaveBeenCalled();
  });

  it("uses only real Asset ownership rows rather than mutable Take provenance", () => {
    const snapshot = snapshotFixture();
    snapshot.takes[0].provenance = { sourceProjectId: ids.hidden };
    expect(libraryAssetSourceProject(snapshot, snapshot.takes[0].assetId)).toBeUndefined();
    Object.assign(snapshot.assets.find(asset => asset.id === snapshot.takes[0].assetId)!, { projectId: ids.project });
    expect(libraryAssetSourceProject(snapshot, snapshot.takes[0].assetId)).toBe(ids.project);
    Object.assign(snapshot.assets.find(asset => asset.id === snapshot.takes[0].assetId)!, { projectId: ids.hidden });
    expect(libraryAssetSourceProject(snapshot, snapshot.takes[0].assetId)).toBe(ids.hidden);
  });
});
