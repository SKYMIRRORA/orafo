import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { getSnapshot } from '@/lib/orafo/projects';
import { memberTargetProblem, memberTargetsFromSnapshot, type MemberTargets } from '@/lib/orafo/member-targets';
import type { PersonalRuntimeScope } from '@/lib/orafo/personal-agent-runtime';
import './member-target-picker.css';

export type MemberTargetPickerProps = {
  namespace: string | null;
  conversationId: string | null;
  scope?: PersonalRuntimeScope;
  disabled?: boolean;
  onChange: (scope: PersonalRuntimeScope) => void;
  onBlocked: (reason: string | null) => void;
};
const kinds: Record<string, string> = { note: '文本', script: '剧本', design: '图文', image: '图片', shot: '镜头', video: '视频', audio: '音频', scene: '场景', character: '人物' };

export default function MemberTargetPicker({ namespace, conversationId, scope, disabled = false, onChange, onBlocked }: MemberTargetPickerProps) {
  const projectId = scope?.projectId ?? '';
  const key = JSON.stringify([namespace, conversationId, projectId, scope?.branchId ?? '']);
  const live = useRef({ key, onChange, onBlocked }); live.current = { key, onChange, onBlocked };
  const epoch = useRef(0);
  const [reload, setReload] = useState(0);
  const [state, setState] = useState<{ key: string; targets: MemberTargets | null; loading: boolean; error: string }>({ key, targets: null, loading: !!projectId, error: '' });
  const current = state.key === key ? state : { key, targets: null, loading: !!projectId, error: '' };
  const problem = namespace ? memberTargetProblem(scope, current.targets, current.loading, current.error && '原目标对象暂时无法核对，请重新读取或改为只讨论项目。') : scope?.targetObjectId ? '当前账号尚未核对，原目标对象保留。' : null;

  useLayoutEffect(() => { live.current.onBlocked(problem); return () => { live.current.onBlocked(null); }; }, [key, problem]);
  useEffect(() => {
    const request = ++epoch.current;
    if (!namespace || !projectId) { setState({ key, targets: null, loading: false, error: '' }); return; }
    let active = true;
    setState({ key, targets: null, loading: true, error: '' });
    void getSnapshot(projectId).then(snapshot => {
      const targets = memberTargetsFromSnapshot(snapshot, projectId);
      if (active && request === epoch.current && live.current.key === key) setState({ key, targets, loading: false, error: '' });
    }).catch(() => {
      if (active && request === epoch.current && live.current.key === key) setState({ key, targets: null, loading: false, error: '对象列表暂时没有读出来。可以只讨论项目，选择具体对象前请重新读取。' });
    });
    return () => { active = false; epoch.current++; };
  }, [key, namespace, projectId, reload]);

  const target = scope?.targetObjectId ?? '';
  const options = current.targets?.entities ?? [];
  function choose(next: string) {
    if (disabled || !namespace || !current.targets || live.current.key !== key) return;
    if (next && !current.targets.entities.some(entity => entity.id === next)) return;
    live.current.onChange({ projectId, branchId: current.targets.branchId, ...(next ? { targetObjectId: next } : {}) });
  }
  function discussionOnly() {
    if (disabled || !namespace || !projectId || live.current.key !== key) return;
    live.current.onChange({ projectId, ...(current.targets ? { branchId: current.targets.branchId } : scope?.branchId ? { branchId: scope.branchId } : {}) });
  }

  return <div className="member-target-picker">
    <div className="mtp-controls"><label><span>目标对象</span><select aria-label="成员智能体目标对象" value={target} disabled={disabled || !namespace || !projectId || current.loading || !current.targets} onChange={event => choose(event.target.value)}><option value="">{projectId ? '只讨论此项目，不指定对象' : '选择项目后可指定对象'}</option>{target && !options.some(entity => entity.id === target) && <option value={target}>原目标对象待核对</option>}{options.map(entity => <option key={entity.id} value={entity.id}>{entity.title.trim() || '未命名对象'}（{kinds[entity.type] ?? entity.type}，v{entity.revision}）</option>)}</select></label>{projectId && <button type="button" aria-label="重新读取成员目标对象" disabled={disabled || !namespace || current.loading} onClick={() => setReload(value => value + 1)}><RefreshCw size={14} aria-hidden="true" /></button>}</div>
    {current.loading && projectId && <p role="status">正在核对当前项目与对象…</p>}
    {current.error && <p role="status">{current.error}</p>}
    {problem && <div className="mtp-problem" role="status"><p>{problem}</p>{namespace && projectId && !current.loading && <button type="button" disabled={disabled} onClick={discussionOnly}>{current.targets && scope?.branchId && scope.branchId !== current.targets.branchId ? '使用当前方案，只讨论项目' : '改为只讨论项目'}</button>}</div>}
    {!problem && !current.loading && current.targets && !options.length && <p role="status">这个项目还没有可选择的对象，可以先讨论创作目标。</p>}
  </div>;
}
