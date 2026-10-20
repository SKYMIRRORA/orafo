const KEEP = ["image/png", "image/jpeg", "image/gif"];
const CONVERT = ["image/webp", "image/avif"];
const MAX_BYTES = 20 * 1024 * 1024;

async function toPng(file: File): Promise<Blob | null> {
  const bitmap = await createImageBitmap(file);
  try {
    const canvas = document.createElement("canvas");
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const context = canvas.getContext("2d");
    if (!context) return null;
    context.drawImage(bitmap, 0, 0);
    return await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
  } finally {
    bitmap.close();
  }
}

export async function prepareImageUpload(file: File): Promise<File> {
  if (!KEEP.includes(file.type) && !CONVERT.includes(file.type)) throw new Error("请选择 JPG、PNG、GIF、WebP 或 AVIF 图片");
  if (file.size > MAX_BYTES) throw new Error("图片不能超过 20 MB");
  if (KEEP.includes(file.type)) return file;
  const png = await toPng(file).catch(() => null);
  if (!png) throw new Error("无法读取图片，请选择有效的图片文件");
  return new File([png], `${file.name.replace(/\.[^.]*$/, "")}.png`, { type: "image/png" });
}

// Reference images are validated by the backend more strictly than card uploads:
// PNG or JPEG only, orientation 1, <= 10,000,000 bytes, both sides > 14 px, <= 36 megapixels.
export const REFERENCE_REJECT_MESSAGE = "这张图不能当参考图，换一张 PNG 或 JPEG";
export const REFERENCE_MAX_BYTES = 10_000_000;
export const REFERENCE_MAX_EDGE = 2048;
export const REFERENCE_MIN_EDGE = 15;
const REFERENCE_MAX_PIXELS = 36_000_000;
const REFERENCE_INPUT_TYPES = [...KEEP, ...CONVERT];

export type ReferenceType = "image/png" | "image/jpeg";
export type ReferenceAttempt = { type: ReferenceType; quality?: number; scale: number };
export type ReferenceBitmap = { width: number; height: number; close(): void };
export type ReferenceDeps = {
  decode(file: File): Promise<ReferenceBitmap>;
  encode(bitmap: ReferenceBitmap, width: number, height: number, type: ReferenceType, quality?: number): Promise<Blob | null>;
};

/** Size after the long edge is capped at 2048. Null when the result would be unusable as a reference. */
export function referenceTargetSize(width: number, height: number): { width: number; height: number } | null {
  if (!Number.isFinite(width) || !Number.isFinite(height) || width < 1 || height < 1) return null;
  const long = Math.max(width, height);
  const ratio = long > REFERENCE_MAX_EDGE ? REFERENCE_MAX_EDGE / long : 1;
  const w = Math.round(width * ratio);
  const h = Math.round(height * ratio);
  if (w < REFERENCE_MIN_EDGE || h < REFERENCE_MIN_EDGE || w * h > REFERENCE_MAX_PIXELS) return null;
  return { width: w, height: h };
}

/** Encode attempts in order. JPEG sources stay JPEG; everything else tries PNG first, then JPEG. */
export function referenceAttempts(sourceType: string): ReferenceAttempt[] {
  const attempts: ReferenceAttempt[] = [];
  for (const scale of [1, 0.75, 0.5]) {
    if (sourceType === "image/jpeg") {
      attempts.push({ type: "image/jpeg", quality: 0.92, scale }, { type: "image/jpeg", quality: 0.8, scale });
    } else {
      attempts.push({ type: "image/png", scale }, { type: "image/jpeg", quality: 0.92, scale }, { type: "image/jpeg", quality: 0.8, scale });
    }
  }
  return attempts;
}

const browserDeps: ReferenceDeps = {
  decode: (file) => createImageBitmap(file, { imageOrientation: "from-image" }),
  async encode(bitmap, width, height, type, quality) {
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext("2d");
    if (!context) return null;
    if (type === "image/jpeg") {
      context.fillStyle = "#ffffff";
      context.fillRect(0, 0, width, height);
    }
    context.drawImage(bitmap as ImageBitmap, 0, 0, width, height);
    return new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, quality));
  },
};

/**
 * Turns a user file into a reference image the backend accepts: EXIF orientation applied by the decoder,
 * long edge <= 2048, PNG or JPEG, <= 10,000,000 bytes. Throws an Error carrying only REFERENCE_REJECT_MESSAGE.
 */
export async function prepareReferenceImage(file: File, deps: ReferenceDeps = browserDeps): Promise<File> {
  const reject = () => new Error(REFERENCE_REJECT_MESSAGE);
  if (!REFERENCE_INPUT_TYPES.includes(file.type) || file.size > MAX_BYTES) throw reject();
  let bitmap: ReferenceBitmap;
  try {
    bitmap = await deps.decode(file);
  } catch {
    throw reject();
  }
  try {
    const base = referenceTargetSize(bitmap.width, bitmap.height);
    if (!base) throw reject();
    for (const attempt of referenceAttempts(file.type)) {
      const size = referenceTargetSize(base.width * attempt.scale, base.height * attempt.scale);
      if (!size) break;
      const blob = await deps.encode(bitmap, size.width, size.height, attempt.type, attempt.quality).catch(() => null);
      if (blob && blob.size > 0 && blob.size <= REFERENCE_MAX_BYTES && blob.type === attempt.type) {
        const ext = attempt.type === "image/png" ? "png" : "jpg";
        return new File([blob], `${file.name.replace(/\.[^.]*$/, "") || "参考图"}.${ext}`, { type: attempt.type });
      }
    }
    throw reject();
  } finally {
    bitmap.close();
  }
}
