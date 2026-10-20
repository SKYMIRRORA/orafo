// Public routes must be selected before the private workspace's AuthGate mounts.
// The studio home and inspiration gallery keep #home, #explore and #assets.
// Community recommendations use #community and do not replace those screens.
export function communityRoute(hash: string): string | null {
  const route = hash.replace(/^#/, "");
  const path = route.split("?")[0];
  if (["community", "bookmarks", "my-posts", "community-profile", "community-notifications", "community-preferences", "community-moderation"].includes(path)) return route;
  if (/^(post|creator)\/[^/?#]+$/.test(path)) return route;
  return null;
}

export function navigateHash(hash: string) {
  const target = hash.startsWith("#") ? hash : `#${hash}`;
  if (window.location.hash !== target) window.history.pushState(null, "", target);
  window.dispatchEvent(new PopStateEvent("popstate"));
}
