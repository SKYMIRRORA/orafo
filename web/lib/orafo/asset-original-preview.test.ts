import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { OriginalAssetDetail } from "@/components/asset-library";
import { Dialog } from "@/components/ui/dialog";
import type { StorageFile } from "./storage-space";

vi.mock("@/components/auth-gate", () => ({
  useSession: () => ({
    session: {
      role: "viewer",
      user: { id: "33333333-3333-4333-8333-333333333333", name: "查看者", role: "viewer" },
      workspace: { id: "44444444-4444-4444-8444-444444444444", name: "预览工作室", role: "viewer" },
      csrfToken: "test-only",
    },
  }),
}));

const file: StorageFile = {
  id: "11111111-1111-4111-8111-111111111111",
  name: "original.png",
  mimeType: "image/png",
  size: 0,
  createdAt: "2026-10-21T20:00:00Z",
  projectId: "22222222-2222-4222-8222-222222222222",
  projectName: "已归档项目",
  projectStatus: "archived",
};

function renderFile(value: StorageFile) {
  const onOpenProject = vi.fn();
  const html = renderToStaticMarkup(createElement(Dialog, null,
    createElement(OriginalAssetDetail, { file: value, onOpenProject }),
  ));
  return { html, onOpenProject };
}

describe("storage original preview contract", () => {
  it("does not invent adoption, purpose or media facts from a stored file row", () => {
    const { html, onOpenProject } = renderFile(file);
    expect(html).toContain("原件与使用记录");
    expect(html).toContain("采用状态请回所属项目核对");
    expect(html).not.toContain("已采用");
    expect(html).not.toContain("未采用");
    expect(html).not.toContain("<dt>用途</dt>");
    expect(html).not.toContain("<dt>画面尺寸</dt>");
    expect(html).not.toContain("<dt>文件校验</dt>");
    expect(html).toContain("<dd>0 B</dd>");
    expect(html).toContain(`href="/api/v1/assets/${file.id}/file"`);
    expect(html).toContain('download="original.png"');
    expect(html).not.toContain("上传资产");
    expect(onOpenProject).not.toHaveBeenCalled();
  });

  it("offers unsupported binary originals as downloads without a text or media preview", () => {
    const { html, onOpenProject } = renderFile({ ...file, name: "archive.bin", mimeType: "application/octet-stream", size: 73 });
    expect(html).toContain("此格式暂不支持在线预览，可以下载原件查看。");
    expect(html).toContain("application/octet-stream");
    expect(html).toContain("<dd>73 B</dd>");
    expect(html).toContain(`href="/api/v1/assets/${file.id}/file"`);
    expect(html).toContain('download="archive.bin"');
    expect(html).not.toMatch(/<(?:img|audio|video|pre)(?:\s|>)/);
    expect(html).not.toContain("文字原件读取失败");
    expect(html).not.toContain("当前文字内容为空");
    expect(onOpenProject).not.toHaveBeenCalled();
  });
});
