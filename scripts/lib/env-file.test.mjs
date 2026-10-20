import assert from "node:assert/strict";
import { test } from "node:test";
import { parseEnvFile, serializeEnvFile } from "./env-file.mjs";

test("parses plain, quoted, commented and blank lines", () => {
  const text = "# comment\r\nA=1\r\n\r\nB=\"a b\"\nC='x=y'\n  D = spaced  \n";
  assert.deepEqual(parseEnvFile(text), { A: "1", B: "a b", C: "x=y", D: "spaced" });
});

test("splits only on the first equals sign", () => {
  assert.deepEqual(parseEnvFile("URL=postgres://u:p@h:1/db?x=1&y=2"), { URL: "postgres://u:p@h:1/db?x=1&y=2" });
});

test("ignores lines without a key", () => {
  assert.deepEqual(parseEnvFile("=nokey\njust text\nOK=yes"), { OK: "yes" });
});

test("serialized output reads back unchanged", () => {
  const values = { A: "1", B: "with space", C: "q\"uote", D: "", E: "x=y" };
  assert.deepEqual(parseEnvFile(serializeEnvFile(values)), values);
});
