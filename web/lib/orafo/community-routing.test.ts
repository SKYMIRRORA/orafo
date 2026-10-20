import { describe, expect, it } from "vitest";
import { communityRoute } from "./community-routing";

describe("public community routing boundary", () => {
  it("allows share links and preserves their search or comment location", () => {
    expect(communityRoute("#post/12?comment=34")).toBe("post/12?comment=34");
    expect(communityRoute("#creator/alice")).toBe("creator/alice");
    expect(communityRoute("#community?tab=latest&q=雨夜")).toBe("community?tab=latest&q=雨夜");
  });
  it("keeps assets, source projects and the existing studio screens behind authentication", () => {
    for (const hash of ["#assets", "#editor/12", "#projects", "#home", "#explore", "#explore?tab=latest", "#skills", "#knowledge", "#director", "#post/12/private", "#explore-private"]) {
      expect(communityRoute(hash)).toBeNull();
    }
  });
  it("routes personal community views through a shell that can request login", () => {
    for (const path of ["bookmarks", "my-posts", "community-profile", "community-preferences", "community-notifications", "community-moderation"]) expect(communityRoute(`#${path}`)).toBe(path);
  });
});
