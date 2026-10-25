/** Recover the original operation first; selection and draft restoration belong to its still-current page. */
export async function restoreProductVisualSourceOperation(input: { productId: string; current: () => boolean; preserveDraft: () => void; recover: () => Promise<unknown>; selectAndRead: (productId: string) => Promise<void> }): Promise<void> {
  const check = () => { if (!input.current()) throw new Error("已离开原商品来源；没有切换其他工程的选择或草稿。"); };
  check(); input.preserveDraft();
  await input.recover(); check();
  await input.selectAndRead(input.productId); check();
}
