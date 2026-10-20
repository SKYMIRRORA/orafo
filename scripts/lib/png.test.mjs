import assert from "node:assert/strict";
import { test } from "node:test";
import { crc32, inflateSync } from "node:zlib";
import { encodePng } from "./png.mjs";

const SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

function readPng(buffer) {
  assert.ok(buffer.subarray(0, 8).equals(SIGNATURE), "PNG signature");
  let offset = 8;
  let width = 0;
  let height = 0;
  const idat = [];
  while (offset + 12 <= buffer.length) {
    const length = buffer.readUInt32BE(offset);
    const type = buffer.subarray(offset + 4, offset + 8);
    const data = buffer.subarray(offset + 8, offset + 8 + length);
    const stored = buffer.readUInt32BE(offset + 8 + length);
    const actual = crc32(Buffer.concat([type, data])) >>> 0;
    assert.equal(stored, actual, `CRC of ${type.toString("ascii")}`);
    const name = type.toString("ascii");
    if (name === "IHDR") {
      assert.equal(data.length, 13);
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
      assert.equal(data[8], 8, "bit depth");
      assert.equal(data[9], 2, "RGB color type");
      assert.equal(data[10], 0);
      assert.equal(data[11], 0);
      assert.equal(data[12], 0);
    }
    if (name === "IDAT") idat.push(data);
    offset += 12 + length;
    if (name === "IEND") break;
  }
  const inflated = inflateSync(Buffer.concat(idat));
  assert.equal(inflated.length, height * (1 + width * 3));
  return { width, height, inflated };
}

test("encodePng writes an 8-bit RGB PNG with valid chunks", () => {
  const width = 3;
  const height = 2;
  const png = encodePng(width, height, (x, y) => [x * 40, y * 80, 255]);
  const parsed = readPng(png);
  assert.equal(parsed.width, width);
  assert.equal(parsed.height, height);
  assert.equal(parsed.inflated[0], 0);
  assert.deepEqual([...parsed.inflated.subarray(1, 4)], [0, 0, 255]);
  assert.equal(parsed.inflated[1 + width * 3], 0);
  assert.deepEqual([...parsed.inflated.subarray(1 + width * 3 + 1, 1 + width * 3 + 4)], [0, 80, 255]);
});
