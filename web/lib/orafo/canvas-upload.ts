import { uploadMediaType } from "./media-library";

export type CanvasUploadKind = "image" | "video" | "audio" | "text";

type UploadView = { key: string; nodeId: string; enabled: boolean };
type UploadIntent = { epoch: number; nodeId: string; fromNode: string | null };

/** Retires an open picker/read across scope or selection changes, including ABA.
 * Only the node selection made by this upload itself can continue the intent. */
export class CanvasUploadScopeFence {
  private view: UploadView | null = null;
  private epoch = 0;
  private intent: UploadIntent | null = null;

  retire() { this.epoch++; this.intent = null; }

  observe(view: UploadView) {
    const previous = this.view;
    if (!previous || previous.key !== view.key || !view.enabled || !previous.enabled) this.retire();
    else if (previous.nodeId !== view.nodeId) {
      if (this.intent?.nodeId === view.nodeId && this.intent.fromNode === previous.nodeId) this.intent.fromNode = null;
      else this.retire();
    }
    this.view = view;
  }

  begin(assertScope: () => void) {
    if (!this.view?.enabled) throw new Error("上传页面已改变，请重新选择文件。");
    const intent: UploadIntent = { epoch: this.epoch, nodeId: this.view.nodeId, fromNode: null };
    this.intent = intent;
    const assertCurrent = () => {
      if (this.intent !== intent || this.epoch !== intent.epoch || !this.view?.enabled) throw new Error("上传页面已改变，原文件没有继续写入。");
      assertScope();
    };
    assertCurrent();
    return {
      assertCurrent,
      createdNode: (nodeId: string) => {
        assertCurrent();
        intent.fromNode = this.view!.nodeId;
        intent.nodeId = nodeId;
      },
    };
  }
}

/** Card upload accepts the same 100 MiB ceiling as the asset service. */
export const CANVAS_MEDIA_UPLOAD_BYTES = 100 * 1024 * 1024;
export const CANVAS_TEXT_NODE_LIMIT = 8000;

export function canvasUploadPlan(file: Pick<File, "name" | "type" | "size">): { kind: CanvasUploadKind } | { error: string } {
  if (!Number.isFinite(file.size) || file.size <= 0) return { error: "文件是空的" };
  const media = uploadMediaType(file);
  const extension = file.name.split(".").at(-1)?.toLowerCase();
  const kind = media?.kind ?? (extension === "webp" || extension === "avif" ? "image" : null);
  if (!kind) return { error: "请选择图片、视频、音频或纯文字" };
  if ((kind === "video" || kind === "audio") && file.size > CANVAS_MEDIA_UPLOAD_BYTES) return { error: "音视频不能超过 100 MB" };
  return { kind };
}

/** Keeps the first 8000 Unicode characters. A leading BOM is not part of the text. */
export function canvasUploadText(raw: string, limit = CANVAS_TEXT_NODE_LIMIT) {
  const chars = Array.from(raw.replace(/^\uFEFF/, ""));
  if (!chars.length) return null;
  return { text: chars.slice(0, limit).join(""), truncated: chars.length > limit };
}
