import './model-preference-sync.css';
import { useState } from 'react';
import { useAccountControls } from '@/lib/orafo/use-account-controls';

// The same CAS client handles model choices and all other account preferences.
// A click stages a local draft; saving and unknown recovery stay explicit.
export function ModelPreferenceSync() {
  const { state, client, captureCurrent } = useAccountControls();
  const [error, setError] = useState('');
  if (state.phase === 'unavailable') return null;
  async function run(action: 'save' | 'read' | 'baseline') {
    setError('');
    try {
      if (!client) throw new Error('当前偏好范围尚未核对。');
      const current = captureCurrent();
      if (action === 'save') await client.save(client.snapshot().value, current);
      else if (action === 'baseline') await client.useServerBaseline(current);
      else await client.load(current);
    } catch (cause) { setError(cause instanceof Error ? cause.message : '偏好暂时无法读取，本机选择仍保留。'); }
  }
  return <div className="composer-model-sync" onClick={event => event.stopPropagation()}>
    <p role="status">{error || state.message || (state.dirty ? '模型选择已暂存；保存账号偏好后可在其他设备读取。' : '模型偏好已从当前账号读取。')}</p>
    <button type="button" disabled={state.phase === 'saving' || state.phase === 'loading'} onClick={() => void run('read')}>{state.pending ? '查询原保存' : '读取账号偏好'}</button>
    {state.hasConflict && !state.pending ? <button type="button" onClick={() => void run('baseline')}>保留本机副本，使用服务器偏好</button> : <button type="button" disabled={!state.dirty || !!state.pending || state.revision === null || state.phase === 'saving' || state.phase === 'loading'} onClick={() => void run('save')}>保存账号偏好</button>}
  </div>;
}
