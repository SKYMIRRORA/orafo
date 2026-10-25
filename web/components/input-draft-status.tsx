import { inputDraftStatusLabel, type InputDraftSnapshot } from '@/lib/orafo/cache/input-draft';
import './input-draft-status.css';

export type InputDraftControls = InputDraftSnapshot & {
  canEdit?: boolean; refresh: () => Promise<void>; chooseLocal: () => void; chooseRemote: () => void;
};
export function InputDraftStatus({ draft }: { draft: InputDraftControls }) {
  return <div className="input-draft-status" aria-label="未发送草稿状态">
    <span role="status">{inputDraftStatusLabel(draft.status) || '正在核对草稿服务'}</span>
    {draft.error && <p role="alert">{draft.error}</p>}
    {draft.conflict && <div className="input-draft-conflict">
      <p>当前输入保留本机版本。服务器上的另一份：</p>
      <pre>{draft.conflict.text || '（空草稿）'}</pre>
      <div><button type="button" onClick={draft.chooseLocal}>保留当前输入并保存</button><button type="button" onClick={draft.chooseRemote}>使用服务器版本</button></div>
    </div>}
    {['uncertain', 'error', 'restricted'].includes(draft.status) && <button type="button" onClick={() => void draft.refresh()}>核对原草稿</button>}
  </div>;
}
