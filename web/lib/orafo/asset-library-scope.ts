/** Honest empty-state copy for the active (non-archived) asset catalog scope. */
export function assetLibraryActiveScopeHint(): string {
  return "上传原件，或在项目中开始创作。此页只列未归档项目中的资产；已归档文件请到存储页查看与导入。";
}

/** Results footer when the active catalog has rows. */
export function assetLibraryResultsScopeNote(itemCount: number, hasFailures: boolean): string {
  const noun = hasFailures ? "已读取资产" : "资产";
  return `${itemCount} 项${noun} · 当前可访问的未归档项目。已归档文件请到存储页查看与导入。`;
}
