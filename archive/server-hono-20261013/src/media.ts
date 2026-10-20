import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const mediaDir = fileURLToPath(new URL("../data/media/", import.meta.url));
const types: Record<string, string> = {
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  png: "image/png",
  webp: "image/webp",
  gif: "image/gif",
  avif: "image/avif",
};

export function mediaExtension(contentType: string) {
  if (contentType.includes("png")) return "png";
  if (contentType.includes("webp")) return "webp";
  if (contentType.includes("gif")) return "gif";
  if (contentType.includes("avif")) return "avif";
  return "jpg";
}

export function readLocalMedia(id: string): { bytes: Buffer; contentType: string } | null {
  if (!/^[0-9a-f-]{36}$/i.test(id)) return null;
  for (const extension of Object.keys(types)) {
    const file = path.join(mediaDir, `${id}.${extension}`);
    if (!existsSync(file)) continue;
    return { bytes: readFileSync(file), contentType: types[extension] };
  }
  return null;
}

export function writeLocalMedia(id: string, extension: string, bytes: Uint8Array) {
  if (!/^[0-9a-f-]{36}$/i.test(id) || !types[extension]) return;
  mkdirSync(mediaDir, { recursive: true });
  const file = path.join(mediaDir, `${id}.${extension}`);
  if (!existsSync(file)) writeFileSync(file, bytes);
}
