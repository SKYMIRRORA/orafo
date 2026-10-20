import { crc32, deflateSync } from "node:zlib";

const SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

const GLYPHS = {
  M: [0b10001, 0b11011, 0b10101, 0b10001, 0b10001, 0b10001, 0b10001],
  O: [0b01110, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01110],
  C: [0b01110, 0b10001, 0b10000, 0b10000, 0b10000, 0b10001, 0b01110],
  K: [0b10001, 0b10010, 0b10100, 0b11000, 0b10100, 0b10010, 0b10001],
};

function chunk(type, data) {
  const name = Buffer.from(type);
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length);
  const checksum = Buffer.alloc(4);
  checksum.writeUInt32BE(crc32(Buffer.concat([name, data])) >>> 0);
  return Buffer.concat([length, name, data, checksum]);
}

export function encodePng(width, height, pixel) {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header[8] = 8;
  header[9] = 2;
  const raw = Buffer.alloc(height * (1 + width * 3));
  let offset = 0;
  for (let y = 0; y < height; y += 1) {
    raw[offset] = 0;
    offset += 1;
    for (let x = 0; x < width; x += 1) {
      const [red, green, blue] = pixel(x, y);
      raw[offset] = red;
      raw[offset + 1] = green;
      raw[offset + 2] = blue;
      offset += 3;
    }
  }
  return Buffer.concat([
    SIGNATURE,
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(raw)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

function seedColor(seed) {
  let hash = 2166136261;
  for (const char of String(seed)) {
    hash ^= char.codePointAt(0);
    hash = Math.imul(hash, 16777619);
  }
  hash >>>= 0;
  return [64 + (hash & 127), 48 + ((hash >>> 8) & 95), 96 + ((hash >>> 16) & 127)];
}

export function mockImage(width, height, seed) {
  const stripe = seedColor(seed);
  const scale = Math.max(1, Math.round(height / 5 / 7));
  const text = "MOCK";
  const gap = scale;
  const textWidth = text.length * 5 * scale + (text.length - 1) * gap;
  const textHeight = 7 * scale;
  const originX = Math.floor((width - textWidth) / 2);
  const originY = Math.floor((height - textHeight) / 2);
  const cell = 5 * scale + gap;
  return encodePng(width, height, (x, y) => {
    const localX = x - originX;
    const localY = y - originY;
    if (localX >= 0 && localY >= 0 && localX < textWidth && localY < textHeight) {
      const index = Math.floor(localX / cell);
      const glyphX = localX - index * cell;
      if (index < text.length && glyphX < 5 * scale) {
        const column = Math.floor(glyphX / scale);
        const row = Math.floor(localY / scale);
        if ((GLYPHS[text[index]][row] & (1 << (4 - column))) !== 0) return [255, 255, 255];
      }
    }
    if ((x + y) % 18 < 6) return stripe;
    return [16, 20, 28];
  });
}
