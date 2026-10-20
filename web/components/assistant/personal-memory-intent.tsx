import { useEffect, useRef, useState } from 'react';
import { Brain, Check, RotateCcw } from 'lucide-react';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { parsePersonalMemoryIntent, rankPersonalMemoryMatches, reviewedPersonalMemoryMutation, type ReviewedPersonalMemory, type PersonalMemoryMutation } from '@/lib/orafo/personal-memory-intent';
import './personal-memory-intent.css';

export type PersonalMemoryIntentProps = { namespace: string | null; projectId?: string; text: string; onHandled: (message: string) => void; onCancel?: () => void };

/** A human review step for a direct request; this component never calls a model. */
export function PersonalMemoryIntent({ namespace, projectId, text, onHandled, onCancel }: PersonalMemoryIntentProps) {
 const intent = parsePersonalMemoryIntent(text);
 const generation = useRef(0);
 const [body, setBody] = useState(intent?.text ?? '');
 const [scope, setScope] = useState<'personal' | 'project'>(intent?.requestedScope ?? 'personal');
 const [memories, setMemories] = useState<ReviewedPersonalMemory[]>([]);
 const [selectedId, setSelectedId] = useState('');
 const [loading, setLoading] = useState(true);
 const [saving, setSaving] = useState(false);
 const [confirm, setConfirm] = useState(false);
 const [pending, setPending] = useState<PersonalMemoryMutation | null>(null);
 const [error, setError] = useState('');
 const [done, setDone] = useState('');

 const load = async (token: number) => {
  setLoading(true);
  try { const out = await api.request<{ memories: ReviewedPersonalMemory[] }>('GET', '/personal-agent/memories'); if (generation.current !== token) return false; setMemories(out.memories); return true; }
  catch { if (generation.current === token) setError('记忆暂时无法读取。原请求仍保留，没有保存或遗忘。'); return false; }
  finally { if (generation.current === token) setLoading(false); }
 };
 useEffect(() => {
  const token = ++generation.current;
  const parsed = parsePersonalMemoryIntent(text);
  setBody(parsed?.text ?? ''); setScope(parsed?.requestedScope ?? 'personal'); setMemories([]); setSelectedId(''); setConfirm(false); setPending(null); setError(''); setDone(''); setSaving(false);
  if (namespace && parsed) void load(token); else setLoading(false);
  return () => { generation.current++; };
 }, [namespace, projectId, text]);
 if (!intent) return null;

 const selected = memories.find(item => item.id === selectedId);
 const scoped = memories.filter(item => item.status !== 'deleted' && (scope === 'personal' ? !item.projectId : projectId && item.projectId === projectId));
 const candidates = rankPersonalMemoryMatches(body || intent.text, scoped);
 const replacement = intent.kind === 'correct' || intent.kind === 'remember' && !!selected;
 const needsSecondReview = intent.kind === 'forget' || replacement;
 const disabled = loading || saving || !!pending || !!done;
 const label = intent.kind === 'forget' ? '遗忘记忆' : replacement ? '更正个人记忆' : '记住偏好';

 const execute = async (command: PersonalMemoryMutation) => {
  const token = generation.current; setSaving(true); setError('');
  try {
   const out = await api.request<ReviewedPersonalMemory>(command.method, command.path, command.body, undefined, { keepalive: true });
   if (generation.current !== token) return;
   const result = command.method === 'DELETE' ? '已遗忘所选记忆，后续请求不再使用。' : out.status === 'deleted' ? '原操作已核对，这条记忆已被遗忘，没有重新保存。' : out.status === 'inactive' ? '原操作已核对，这条记忆目前停用。' : `已${replacement ? '更正' : '记住'}${scope === 'project' ? '当前项目' : '个人通用'}偏好：${out.text}`;
   setPending(null); setDone(result); onHandled(result);
  } catch (cause) {
   if (generation.current !== token) return;
   if (cause instanceof OrafoApiError && cause.status === 409) {
    setPending(null); setConfirm(false); setSelectedId('');
    const loaded = await load(token);
    if (generation.current === token) setError(loaded ? '记录已改变。草稿保留，请重新选择并审阅当前记录。' : '记录已改变。草稿保留，请先重新读取记忆。');
   } else if (cause instanceof OrafoApiError && cause.status > 0 && ![502, 503, 504].includes(cause.status)) {
    setPending(null); setConfirm(false); setError('这次记忆操作没有完成。请检查正文、范围和所选记录。');
   } else { setPending(command); setError('操作结果尚未确认。只会以原编号重试，不会另建一条记忆。'); }
  } finally { if (generation.current === token) setSaving(false); }
 };
 const submit = () => {
  try {
   // Build only after the final review. Editing starts a new command; uncertain
   // requests retain this exact payload and message ID for the retry button.
   const command = reviewedPersonalMemoryMutation({ intent, text: body, scope, projectId, selected, messageId: crypto.randomUUID(), id: crypto.randomUUID() });
   if (needsSecondReview && !confirm) { setConfirm(true); setError(''); return; }
   void execute(command);
  } catch (cause) { setError(cause instanceof Error ? cause.message : '请先核对记忆正文和范围。'); }
 };
 const setScopeAndReset = (next: 'personal' | 'project') => { setScope(next); setSelectedId(''); setConfirm(false); };
 return <section className="personal-memory-intent" aria-label="个人记忆审阅">
  <header><Brain size={18} /><div><h3>{label}</h3><p>先核对内容与适用范围，再由你确认。</p></div></header>
  <p className="pmi-original">你的原话 · {intent.original}</p>
  {done ? <p className="pmi-done" role="status"><Check size={16} />{done}</p> : <>
   {intent.kind !== 'forget' && <label className="pmi-field">要记住的正文<textarea aria-label="待审阅记忆正文" rows={3} maxLength={500} value={body} disabled={disabled || confirm} onChange={event => { setBody(event.target.value); setConfirm(false); }} /><small>可直接修改；本次要求不会自动变成长期偏好。</small></label>}
   <label className="pmi-field">适用范围<select aria-label="待审阅记忆范围" value={scope} disabled={disabled || confirm} onChange={event => setScopeAndReset(event.target.value as 'personal' | 'project')}><option value="personal">个人通用 · 跨项目</option><option value="project" disabled={!projectId}>当前项目{projectId ? '' : ' · 需先打开项目'}</option></select></label>
   <label className="pmi-field">{intent.kind === 'forget' ? '选择要遗忘的记录' : replacement || intent.kind === 'correct' ? '选择被更正的原记录' : '已有记录（可选）'}<select aria-label="选择已有个人记忆" value={selectedId} disabled={disabled || confirm} onChange={event => { setSelectedId(event.target.value); setConfirm(false); }}><option value="">{intent.kind === 'remember' ? '新增一条记忆；选择旧记录则更正替代' : '请明确选择一条记录'}</option>{candidates.map(item => <option key={item.id} value={item.id} disabled={intent.kind !== 'forget' && item.status !== 'active'}>{item.status === 'inactive' ? '[已停用] ' : ''}{item.text}</option>)}</select></label>
   {loading && <p className="pmi-note" role="status">正在读取个人记忆…</p>}
   {selected && <div className="pmi-selected"><small>原记录 · 版本 {selected.revision} · {selected.projectId ? '当前项目' : '个人通用'}</small><p>{selected.text}</p></div>}
   {!loading && candidates.length === 0 && <p className="pmi-note">此范围还没有记忆。{intent.kind !== 'remember' ? '请检查范围；没有选中记录时不会执行。' : ''}</p>}
   {confirm && <div className="pmi-confirm" role="group" aria-label="再次确认记忆操作"><strong>{intent.kind === 'forget' ? '确认遗忘上面所选的这一条？' : '确认用新正文替代上面的原记录？'}</strong><p>{intent.kind === 'forget' ? '原记录正文将被清除，后续请求不再使用。' : '新正文将保存，旧记录停用；其他记忆不变。'}</p></div>}
   {error && <p className="pmi-error" role="alert">{error}</p>}
   <div className="pmi-actions">
    {onCancel && <button type="button" disabled={saving} onClick={onCancel}>取消</button>}
    {confirm && !pending && <button type="button" disabled={saving} onClick={() => setConfirm(false)}>返回编辑</button>}
    {pending ? <button type="button" className="pmi-primary" disabled={saving} onClick={() => void execute(pending)}><RotateCcw size={14} />核对并重试原操作</button> : <button type="button" className="pmi-primary" disabled={!namespace || disabled || scope === 'project' && !projectId || intent.kind !== 'remember' && !selected || intent.kind !== 'forget' && !body.trim()} onClick={submit}>{saving ? '保存中…' : needsSecondReview ? confirm ? '确认并执行' : intent.kind === 'forget' ? '审阅遗忘' : '审阅更正' : '保存这条记忆'}</button>}
    {error && !pending && <button type="button" disabled={saving || loading} onClick={() => { setError(''); void load(generation.current); }}>重新读取</button>}
   </div>
  </>}
 </section>;
}
