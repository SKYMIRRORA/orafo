import { describe, expect, it } from "vitest";
import { filmImageSemanticSource } from "./film-image-source";

const source = () => ({ schemaVersion: 1, projectionVersion: 2, entityId: "original-shot", entityType: "shot", title: "同一镜", visualStyle: "手绘", sceneId: "original-scene", startState: { actors: [{ actorId: "original-actor", position: "门前", pose: "站立", facing: "向右" }], fixtures: [] }, screenDirection: "向右", camera: { framing: "中景" }, subjects: [{ entityId: "original-actor", entityType: "character", title: "人物", design: { kind: "character", face: "双圆眼" } }, { entityId: "original-scene", entityType: "location", title: "门廊", design: { kind: "scene", layout: "门中", fixtures: [] } }], referenceImages: [{ entityId: "original-actor", sha256: "a".repeat(64), sourceDigest: "c".repeat(64) }, { entityId: "original-scene", sha256: "b".repeat(64), sourceDigest: "d".repeat(64) }] });
describe("full image-stage material semantic comparison without duplicating Go hash encoding", () => {
  it("survives archive entity remapping, JSON key order and subject enumeration order", () => {
    const original = source(), imported = JSON.parse(JSON.stringify(original).replaceAll("original-shot", "imported-shot").replaceAll("original-actor", "imported-actor").replaceAll("original-scene", "imported-scene"));
    imported.subjects.reverse(); imported.referenceImages.reverse(); imported.camera = { framing: "中景" };
    expect(filmImageSemanticSource(imported)).toBe(filmImageSemanticSource(original));
    imported.subjects.find((subject: { entityType: string }) => subject.entityType === "character").design.face = "另一张脸";
    expect(filmImageSemanticSource(imported)).not.toBe(filmImageSemanticSource(original));
  });
  it("does not confuse a swapped subject-to-picture assignment with an unchanged reference set", () => {
    const original = source(), swapped = structuredClone(original);
    [swapped.referenceImages[0].entityId, swapped.referenceImages[1].entityId] = [swapped.referenceImages[1].entityId, swapped.referenceImages[0].entityId];
    expect(filmImageSemanticSource(swapped)).not.toBe(filmImageSemanticSource(original));
  });
  it("rejects missing versions and unknown reference owners rather than treating them as empty source", () => {
    const original = source();
    expect(filmImageSemanticSource({ ...original, projectionVersion: 1 })).toBeNull();
    expect(filmImageSemanticSource({ ...original, referenceImages: [{ ...original.referenceImages[0], entityId: "foreign" }] })).toBeNull();
  });
});
