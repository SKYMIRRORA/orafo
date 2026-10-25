import type { LocalDraftSnapshot } from '@/lib/orafo/local-conversation-draft';
import './conversation-draft-status.css';
import { InputDraftStatus, type InputDraftControls } from '@/components/input-draft-status';

export type ConversationDraftStatusProps = { snapshot: LocalDraftSnapshot; onRestore: (id: string) => void; onConfirmSources?: () => void; server?: InputDraftControls };
export function ConversationDraftStatus({ snapshot, onRestore, onConfirmSources, server }: ConversationDraftStatusProps) {
  if (!server && !snapshot.text && !snapshot.alternatives.length && !snapshot.error) return null;
  return <div className="node-conversation-draft-status">
    {server && <InputDraftStatus draft={server} />}
    {snapshot.error && <p role="alert">{snapshot.error}</p>}
    {!server && !snapshot.error && <p role="status">草稿已保存在本机，尚未发送；其他设备尚未同步。</p>}
    {snapshot.textOnly && <p>草稿只保存文字，不包含附件。</p>}
    {snapshot.sourceChanged && <div role="alert"><p>原引用的版本、顺序或可用性已变化。本机只恢复文字与来源编号，不恢复附件。请核对当前节点和素材后再发送。</p>{onConfirmSources && <button type="button" onClick={onConfirmSources}>已核对当前来源，保留文字继续</button>}</div>}
    {snapshot.alternatives.length > 0 && <details><summary>还有 {snapshot.alternatives.length} 份本机草稿，均已保留</summary>{snapshot.alternatives.map(row => <div key={row.id}><p>{row.text}</p><button type="button" onClick={() => onRestore(row.id)}>恢复这份草稿</button></div>)}</details>}
  </div>;
}
