import type { ProjectStore } from "./store";

export async function saveProjectsBeforeSignOut(store: Pick<ProjectStore, "save" | "flushAll" | "pendingProjectIds">, isCurrent: () => boolean, signOut: () => Promise<void>): Promise<void> {
  const assertScope = () => { if (!isCurrent()) throw new Error("账号或工作室已切换，本次退出已结束。"); };
  assertScope();
  for (let pass = 0; ; pass++) {
    const pending = store.pendingProjectIds();
    if (!pending.length) break;
    if (pass >= 3) throw new Error("仍有编辑正在保存，请等待保存完成后再退出。");
    for (const id of new Set(pending)) {
      await store.save(id);
      assertScope();
    }
  }
  await store.flushAll();
  assertScope();
  if (store.pendingProjectIds().length) throw new Error("仍有编辑尚未完成保存，请完成保存后再退出。");
  await signOut();
}
