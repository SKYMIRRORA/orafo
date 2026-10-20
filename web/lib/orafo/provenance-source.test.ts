import { describe, expect, it } from "vitest";
import { provenanceSource } from "./provenance-source";

describe("recorded provenance source", () => {
  it("accepts recorded generation and upload identities without guessing from labels", () => {
    expect(provenanceSource({ runId: "run-original", uploadSessionId: "upload-reference" })).toEqual({ origin: "generated", runId: "run-original" });
    expect(provenanceSource({ uploadSessionId: "upload-original" })).toEqual({ origin: "upload" });
    expect(provenanceSource({ origin: "upload", provider: "configured-provider", fileName: "generated.png" })).toEqual({});
  });

  it.each([undefined, null, false, 42, "upload", [], { runId: "" }, { runId: " \t\n ", uploadSessionId: " " }, { runId: 123, uploadSessionId: {} }, { runId: ["run-id"], uploadSessionId: false }, Object.create({ runId: "inherited-run", uploadSessionId: "inherited-upload" })])("keeps missing or malformed provenance unknown: %j", (value) => {
    expect(provenanceSource(value)).toEqual({});
  });

  it("keeps a real upload identity when the run field is blank or malformed", () => {
    expect(provenanceSource({ runId: " ", uploadSessionId: "upload-original" })).toEqual({ origin: "upload" });
    expect(provenanceSource({ runId: {}, uploadSessionId: "upload-original" })).toEqual({ origin: "upload" });
  });
});
