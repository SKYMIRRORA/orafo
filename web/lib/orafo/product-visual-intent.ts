/** The original page may disappear while saving its canvas before a method action. */
export async function runProductVisualIntent(input: { before?: () => Promise<unknown>; current: () => boolean; action: () => Promise<void> }): Promise<void> {
  const check = () => { if (!input.current()) throw new Error("已离开原商品工作区；没有继续发送后续操作。"); };
  check();
  if (input.before) { await input.before(); check(); }
  await input.action();
  check();
}
