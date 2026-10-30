"use client";

import { useCallback, useEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { getSessionScope, onSessionScope } from "./session-scope";
import { subscribeAccountControls } from "./account-controls";
import {
  readStarredSkillIds,
  toggleStarredSkillId as toggleStarredSkillIdHelper,
  writeStarredSkillIds as writeStarredSkillIdsHelper,
} from "./composer-picks";

const PAGE_STAR_PREFIX = "orafo.skills.starred.v1.";
const EMPTY_SERVER_STARRED: string[] = [];

function subscribeStarred(listener: () => void) {
  const unsubAccount = subscribeAccountControls(listener);
  const unsubSession = onSessionScope(listener);
  return () => {
    unsubAccount();
    unsubSession();
  };
}

/** One-shot: move home-page scoped local stars into composer-picks helpers. */
export function migrateLegacyPageStarredSkillIds(workspaceId: string, userId: string, valid: readonly string[]) {
  if (!workspaceId || !userId || typeof globalThis.localStorage === "undefined") return false;
  const key = `${PAGE_STAR_PREFIX}${workspaceId}:${userId}`;
  try {
    const raw = globalThis.localStorage.getItem(key);
    if (!raw) return false;
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed) || !parsed.every((item) => typeof item === "string")) {
      globalThis.localStorage.removeItem(key);
      return false;
    }
    if (readStarredSkillIds(valid).length === 0 && parsed.length > 0) {
      writeStarredSkillIdsHelper(parsed, valid);
    }
    globalThis.localStorage.removeItem(key);
    return true;
  } catch {
    try {
      globalThis.localStorage.removeItem(key);
    } catch {
      /* ignore */
    }
    return false;
  }
}

/**
 * C-02 consumer for writeStarredSkillIds / readStarredSkillIds without owning page.tsx alone.
 * Logged-in stars go through account preferences CAS; unavailable falls back to helper local key.
 */
export function useStarredSkillIds(validIds: readonly string[]) {
  const validKey = validIds.join("\0");
  const validRef = useRef(validIds);
  validRef.current = validIds;
  const getSnapshot = useCallback(() => readStarredSkillIds(validRef.current), [validKey]);
  const starredSkillIds = useSyncExternalStore(subscribeStarred, getSnapshot, () => EMPTY_SERVER_STARRED);

  useEffect(() => {
    const session = getSessionScope();
    if (session.phase !== "active" || !session.identity) return;
    const [workspaceId, userId] = session.identity.split(":");
    if (!workspaceId || !userId) return;
    migrateLegacyPageStarredSkillIds(workspaceId, userId, validRef.current);
  }, [validKey]);

  const writeStarredSkillIds = useCallback((ids: readonly string[]) => writeStarredSkillIdsHelper(ids, validRef.current), [validKey]);
  const toggleStarredSkillId = useCallback((id: string) => toggleStarredSkillIdHelper(id, validRef.current), [validKey]);

  return useMemo(
    () => ({ starredSkillIds, writeStarredSkillIds, toggleStarredSkillId }),
    [starredSkillIds, writeStarredSkillIds, toggleStarredSkillId],
  );
}
