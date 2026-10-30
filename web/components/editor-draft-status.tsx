import { editorDraftHasBody, type EditorDraftSnapshot } from '@/lib/orafo/editor-draft';

export function EditorDraftStatus<T>({ snapshot, onRestore, hasBody }: { snapshot: EditorDraftSnapshot<T>; onRestore?: (id: string) => void; hasBody?: boolean }) {
  const contentful = snapshot.value !== null && (hasBody ?? editorDraftHasBody(snapshot.value));
  return <div className="editor-draft-status" style={{ fontSize: 12, lineHeight: 1.7, color: 'var(--muted-foreground, #888)' }}>
    {'saving' in snapshot && snapshot.saving === true ? <p role="status">正在保存本机草稿，请稍候再关闭页面。</p> : snapshot.error ? <p role="alert">{snapshot.error}</p> : contentful ? <p role="status">{snapshot.recovered ? '已恢复本机草稿' : '草稿已保存在本机'} · 同一浏览器重新打开可继续</p> : null}
    {!!snapshot.alternatives.length && <details><summary>另有 {snapshot.alternatives.length} 份窗口草稿，均已保留</summary>{snapshot.alternatives.map(choice => <p key={choice.id}>{new Date(choice.updatedAt).toLocaleString()}{onRestore && <button type="button" onClick={() => onRestore(choice.id)}>恢复这份草稿</button>}</p>)}</details>}
  </div>;
}
