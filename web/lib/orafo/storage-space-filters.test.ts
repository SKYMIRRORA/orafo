import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  clearStorageSpaceFilters,
  emptyStorageFileFilter,
  parseStorageSpaceFilterKeep,
  readStorageSpaceFilters,
  rememberStorageSpaceFilters,
} from "./storage-space-filters";

const SCOPE = "workspace-one:user-one";
const OTHER = "workspace-two:user-two";
const store = new Map<string, string>();

beforeEach(() => {
  store.clear();
  vi.stubGlobal("sessionStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => { store.set(key, value); },
    removeItem: (key: string) => { store.delete(key); },
    clear: () => store.clear(),
    key: () => null,
    get length() { return store.size; },
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("storage-space-filters keep (W06)", () => {
  it("remembers and restores filter + search for the same scope", () => {
    const keep = { filter: { media: "video", query: "archive", order: "newest" as const }, search: "archive" };
    rememberStorageSpaceFilters(SCOPE, keep);
    expect(readStorageSpaceFilters(SCOPE)).toEqual(keep);
    expect(readStorageSpaceFilters(OTHER)).toBeNull();
  });

  it("ignores malformed or unknown filter values", () => {
    expect(parseStorageSpaceFilterKeep(null)).toBeNull();
    expect(parseStorageSpaceFilterKeep({ search: "x" })).toBeNull();
    expect(parseStorageSpaceFilterKeep({ filter: { media: "all", query: "", order: "weird" }, search: "" })).toBeNull();
    expect(parseStorageSpaceFilterKeep({ filter: { media: "nope", query: "", order: "size" }, search: "" })).toBeNull();
    store.set(`orafo:storage-space-filters:v1:${SCOPE}`, "{not-json");
    expect(readStorageSpaceFilters(SCOPE)).toBeNull();
    rememberStorageSpaceFilters(SCOPE, { filter: { media: "all", query: "", order: "weird" as "size" }, search: "" });
    expect(readStorageSpaceFilters(SCOPE)).toBeNull();
  });

  it("clears keep and exposes empty defaults", () => {
    rememberStorageSpaceFilters(SCOPE, { filter: { media: "image", query: "shot", order: "name" }, search: "shot draft" });
    clearStorageSpaceFilters(SCOPE);
    expect(readStorageSpaceFilters(SCOPE)).toBeNull();
    expect(emptyStorageFileFilter()).toEqual({ media: "all", query: "", order: "size" });
  });
});
