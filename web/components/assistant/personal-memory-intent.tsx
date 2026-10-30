import { useEffect, useRef, useState } from 'react';
import { Brain, Check } from 'lucide-react';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { usePersonalCommandJournal } from '@/lib/orafo/use-personal-command-journal';
import { PersonalCommandNotSentError } from '@/lib/orafo/personal-command-journal';
import { PersonalCommandRecovery } from './personal-command-recovery';
import { parsePersonalMemoryIntent, rankPersonalMemoryMatches, reviewedPersonalMemoryMutation, type ReviewedPersonalMemory, type PersonalMemoryMutation } from '@/lib/orafo/personal-memory-intent';
import { isMemberAgentNamespace, personalPrivateMutationRefused } from '@/lib/orafo/personal-member-boundary';
import './personal-memory-intent.css';

export type PersonalMemoryIntentProps = { namespace: string | null; projectId?: string; text: string; onHandled: (message: string) => void; onCancel?: () => void };

/** A human review step for a direct request; this component never calls a model. */
export function PersonalMemoryIntent({ namespace, projectId, text, onHandled, onCancel }: PersonalMemoryIntentProps) {
 const authoring = usePersonalCommandJournal(namespace);
 const intent = parsePersonalMemoryIntent(text);
 const generation = useRef(0);
 const submittedId = useRef<string | null>(null);
 const [body, setBody] = useState(intent?.text ?? '');
 const [scope, setScope] = useState<'personal' | 'project'>(intent?.requestedScope ?? 'personal');
 const [memories, setMemories] = useState<ReviewedPersonalMemory[]>([]);
 const [selectedId, setSelectedId] = useState('');
 const [loading, setLoading] = useState(true);
 const [readError, setReadError] = useState('');
 const [saving, setSaving] = useState(false);
 const [confirm, setConfirm] = useState(false);
 const [error, setError] = useState('');
 const [done, setDone] = useState('');

 const memberScoped = isMemberAgentNamespace(namespace);
 const load = async (token: number) => {
  if (memberScoped) { setLoading(false); setReadError(personalPrivateMutationRefused('memory')); return false; }
  setLoading(true);
  try { const out = await api.request<{ memories: ReviewedPersonalMemory[] }>('GET', '/personal-agent/memories'); if (generation.current !== token) return false; setMemories(out.memories); setReadError(''); return true; }
  catch { if (generation.current === token) setReadError('记忆暂时无法读取。原请求仍保留，没有保存或遗忘。'); return false; }
  finally { if (generation.current === token) setLoading(false); }
 };
 useEffect(() => {
  const token = ++generation.current;
  submittedId.current=null;
  const parsed = parsePersonalMemoryIntent(text);
  setBody(parsed?.text ?? ''); setScope(parsed?.requestedScope ?? 'personal'); setMemories([]); setSelectedId(''); setConfirm(false); setError(''); setReadError(''); setDone(''); setSaving(false);
  if (namespace && parsed) void load(token); else setLoading(false);
  return () => { generation.current++; };
 }, [namespace, projectId, text, authoring.scopeKey]);
 if (!intent) return null;

 const selected = memories.find(item => item.id === selectedId);
 const scoped = memories.filter(item => item.status !== 'deleted' && (scope === 'personal' ? !item.projectId : projectId && item.projectId === projectId));
 const candidates = rankPersonalMemoryMatches(body || intent.text, scoped);
 const replacement = intent.kind === 'correct' || intent.kind === 'remember' && !!selected;
 const needsSecondReview = intent.kind === 'forget' || replacement;
 const disabled = loading || !!readError || saving || !authoring.canWrite || !!done;
 const label = intent.kind === 'forget' ? '遗忘记忆' : replacement ? '更正个人记忆' : '记住偏好';

 const execute = async (command: PersonalMemoryMutation) => {
  if (memberScoped) { setError(personalPrivateMutationRefused('memory')); return; }
  submittedId.current=String(command.body.messageId);
  const token = generation.current; setSaving(true); setError('');
  try {
   const out = await authoring.journal.execute<ReviewedPersonalMemory>(command);
   if (generation.current !== token) return;
   const result = command.method === 'DELETE' ? '已遗忘所选记忆，后续请求不再使用。' : out.status === 'deleted' ? '原操作已核对，这条记忆已被遗忘，没有重新保存。' : out.status === 'inactive' ? '原操作已核对，这条记忆目前停用。' : `已${replacement ? '更正' : '记住'}${scope === 'project' ? '当前项目' : '个人通用'}偏好：${out.text}`;
   setDone(result); onHandled(result);
  } catch (cause) {
   if (generation.current !== token) return;
   if(cause instanceof PersonalCommandNotSentError) setError(cause.message);
   else if (cause instanceof OrafoApiError && cause.status === 409) {
    setConfirm(false); setSelectedId('');
    const loaded = await load(token);
    if (generation.current === token) setError(loaded ? '记录已改变。草稿保留，请重新选择并审阅当前记录。' : '记录已改变。草稿保留，请先重新读取记忆。');
   } else if (cause instanceof OrafoApiError && cause.status >= 400 && cause.status < 500 && cause.status !== 408 && cause.code !== 'auth_scope_changed') {
    setConfirm(false); setError('这次记忆操作没有完成。请检查正文、范围和所选记录。');
   } else setError('操作尚未确认或原操作标识未能保存。请检查原操作提示；没有自动重发。');
  } finally { authoring.refresh(); if (generation.current === token) setSaving(false); }
 };
 const submit = () => {
  try {
   // A final review creates one original command. Its durable identifier and
   // digest survive closing; an uncertain result is recovered by GET only.
   const command = reviewedPersonalMemoryMutation({ intent, text: body, scope, projectId, selected, messageId: crypto.randomUUID(), id: crypto.randomUUID() });
   if (needsSecondReview && !confirm) { setConfirm(true); setError(''); return; }
   void execute(command);
  } catch (cause) { setError(cause instanceof Error ? cause.message : '请先核对记忆正文和范围。'); }
 };
 const setScopeAndReset = (next: 'personal' | 'project') => { setScope(next); setSelectedId(''); setConfirm(false); };
 const recoverOriginal = async () => {
  const token = generation.current;
  try { const receipt=await authoring.recover(); if (generation.current !== token) return; const result = '原操作已确认完成。当前资料请重新读取，未重新发送。'; setDone(result); if(receipt.messageId===submittedId.current) onHandled(result); }
  catch { if (generation.current === token) setError('原操作尚未核对，原编号已保留；稍后仍只查询。'); }
 };
 return <section className="personal-memory-intent" aria-label="个人记忆审阅">
  <header><Brain size={18} /><div><h3>{label}</h3><p>先核对内容与适用范围，再由你确认。</p></div></header>
  <p className="pmi-original">你的原话 · {intent.original}</p>
  <PersonalCommandRecovery entry={authoring.entry} error={authoring.error} busy={authoring.busy || saving} onRecover={() => void recoverOriginal()} />
  {done ? <div><p className="pmi-done" role="status"><Check size={16} />{done}</p>{onCancel && <button type="button" onClick={onCancel}>返回对话，保留输入</button>}</div> : <>
   {intent.kind !== 'forget' && <label className="pmi-field">要记住的正文<textarea aria-label="待审阅记忆正文" rows={3} maxLength={500} value={body} disabled={disabled || confirm} onChange={event => { setBody(event.target.value); setConfirm(false); }} /><small>可直接修改；本次要求不会自动变成长期偏好。</small></label>}
   <label className="pmi-field">适用范围<select aria-label="待审阅记忆范围" value={scope} disabled={disabled || confirm} onChange={event => setScopeAndReset(event.target.value as 'personal' | 'project')}><option value="personal">个人通用 · 跨项目</option><option value="project" disabled={!projectId}>当前项目{projectId ? '' : ' · 需先打开项目'}</option></select></label>
   <label className="pmi-field">{intent.kind === 'forget' ? '选择要遗忘的记录' : replacement || intent.kind === 'correct' ? '选择被更正的原记录' : '已有记录（可选）'}<select aria-label="选择已有个人记忆" value={selectedId} disabled={disabled || confirm} onChange={event => { setSelectedId(event.target.value); setConfirm(false); }}><option value="">{intent.kind === 'remember' ? '新增一条记忆；选择旧记录则更正替代' : '请明确选择一条记录'}</option>{candidates.map(item => <option key={item.id} value={item.id} disabled={intent.kind !== 'forget' && item.status !== 'active'}>{item.status === 'inactive' ? '[已停用] ' : ''}{item.text}</option>)}</select></label>
   {loading && <p className="pmi-note" role="status">正在读取个人记忆…</p>}
   {selected && <div className="pmi-selected"><small>原记录 · 版本 {selected.revision} · {selected.projectId ? '当前项目' : '个人通用'}</small><p>{selected.text}</p></div>}
   {!loading && !readError && candidates.length === 0 && <p className="pmi-note">此范围还没有记忆。{intent.kind !== 'remember' ? '请检查范围；没有选中记录时不会执行。' : ''}</p>}
   {confirm && <div className="pmi-confirm" role="group" aria-label="再次确认记忆操作"><strong>{intent.kind === 'forget' ? '确认遗忘上面所选的这一条？' : '确认用新正文替代上面的原记录？'}</strong><p>{intent.kind === 'forget' ? '原记录正文将被清除，后续请求不再使用。' : '新正文将保存，旧记录停用；其他记忆不变。'}</p></div>}
   {error && <p className="pmi-error" role="alert">{error}</p>}
   {readError && <p className="pmi-error" role="alert">{readError}</p>}
   <div className="pmi-actions">
    {onCancel && <button type="button" disabled={saving} onClick={onCancel}>取消</button>}
    {confirm && !authoring.entry && <button type="button" disabled={saving} onClick={() => setConfirm(false)}>返回编辑</button>}
    <button type="button" className="pmi-primary" disabled={!namespace || disabled || scope === 'project' && !projectId || intent.kind !== 'remember' && !selected || intent.kind !== 'forget' && !body.trim()} onClick={submit}>{saving ? '保存中…' : needsSecondReview ? confirm ? '确认并执行' : intent.kind === 'forget' ? '审阅遗忘' : '审阅更正' : '保存这条记忆'}</button>
    {(error || readError) && !authoring.entry && <button type="button" disabled={saving || loading} onClick={() => { setError(''); void load(generation.current); }}>重新读取</button>}
   </div>
  </>}
 </section>;
}
