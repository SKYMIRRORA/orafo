import { useEffect, useRef, useState } from 'react';
import { Check, Pencil, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { api, OrafoApiError, type Method } from '@/lib/orafo/http';
import { archiveFacts, archiveHeadline, correctionLineage, reachLabel, memoryReach } from '@/lib/orafo/personal-archive';
import { memoryWriteConflictMessage } from '@/lib/orafo/personal-memory-write-error';
import { XiaopaiAvatar } from './xiaopai-avatar';
import './personal-agent-settings.css';

type Profile = { revision: number; name: string; instructions: string };
type Memory = { id: string; messageId: string; text: string; projectId?: string; revision: number; status: 'active' | 'inactive' | 'deleted'; createdAt: string; updatedAt: string; supersedesId?: string };
type Mutation = { method: Method; path: string; body: Record<string, unknown> };
type LegacyTask = { id: string; instruction: string; reply: string; projectTitle?: string };
export type PersonalAgentSettingsProps = { namespace: string | null; projectId?: string; onOpenWorkspace?: () => void };

// Authoring resources have independent revisions. Editing a preference never
// writes an execution status or takes a running conversation's lock.
export function PersonalAgentSettings({ namespace, projectId, onOpenWorkspace }: PersonalAgentSettingsProps) {
 const epoch = useRef(0);
 const [profile, setProfile] = useState<Profile | null>(null);
 const [name, setName] = useState('');
 const [instructions, setInstructions] = useState('');
 const [profileLoading, setProfileLoading] = useState(true);
 const [profileSaving, setProfileSaving] = useState(false);
 const [profileError, setProfileError] = useState('');
 const [profilePending, setProfilePending] = useState<Mutation | null>(null);
 const [memories, setMemories] = useState<Memory[]>([]);
 const [memoriesLoading, setMemoriesLoading] = useState(true);
 const [memorySaving, setMemorySaving] = useState(false);
 const [memoryError, setMemoryError] = useState('');
 const [memoryReadError, setMemoryReadError] = useState('');
 const [memoryPending, setMemoryPending] = useState<Mutation | null>(null);
 const [memoryText, setMemoryText] = useState('');
 const [scope, setScope] = useState<'personal' | 'project'>('personal');
 const [editing, setEditing] = useState<{ id: string; correct: boolean } | null>(null);
 const [forgetting, setForgetting] = useState<string | null>(null);
 const [notice, setNotice] = useState('');
 const [legacy, setLegacy] = useState<LegacyTask[] | null>(null);
 const [legacyError, setLegacyError] = useState('');
 const profileInitialized = useRef(false);

 const loadProfile = async (token: number, replaceDraft: boolean) => {
  setProfileLoading(true);
  try { const out = await api.request<Profile>('GET', '/personal-agent/profile'); if (epoch.current !== token) return false; setProfile(out); if (replaceDraft) { setName(out.name); setInstructions(out.instructions); } profileInitialized.current = true; setProfileError(''); return true; }
  catch { if (epoch.current === token) setProfileError('个人资料暂时无法读取，可以继续使用智能体对话。'); return false; }
  finally { if (epoch.current === token) setProfileLoading(false); }
 };
 const loadMemories = async (token: number) => {
  setMemoriesLoading(true);
  try { const out = await api.request<{ memories: Memory[] }>('GET', '/personal-agent/memories'); if (epoch.current !== token) return false; setMemories(out.memories); setMemoryReadError(''); return true; }
  catch { if (epoch.current === token) setMemoryReadError('个人记忆暂时无法读取，当前对话和任务仍可查看。'); return false; }
  finally { if (epoch.current === token) setMemoriesLoading(false); }
 };
 const initializedNamespace = useRef<string | null | undefined>(undefined);
 const profileInFlight = useRef<Mutation | null>(null);
 const memoryInFlight = useRef<Mutation | null>(null);
 useEffect(() => {
  const token = ++epoch.current;
  if (initializedNamespace.current === namespace) {
   setProfileSaving(false); setMemorySaving(false);
   if (profileInFlight.current) setProfilePending(profileInFlight.current);
   if (memoryInFlight.current) setMemoryPending(memoryInFlight.current);
   if (namespace) { void loadProfile(token, !profileInitialized.current); void loadMemories(token); }
   return () => { epoch.current++; };
  }
  initializedNamespace.current = namespace;
  profileInitialized.current = false;
  profileInFlight.current = null; memoryInFlight.current = null;
  setProfile(null); setName(''); setInstructions(''); setMemories([]); setMemoryText(''); setEditing(null); setScope('personal'); setForgetting(null); setProfilePending(null); setMemoryPending(null); setMemoryError(''); setMemoryReadError(''); setNotice(''); setLegacy(null); setLegacyError(''); setProfileSaving(false); setMemorySaving(false);
  if (namespace) { void loadProfile(token, true); void loadMemories(token); }
  else { setProfileLoading(false); setMemoriesLoading(false); }
  return () => { epoch.current++; };
 }, [namespace]);

 const writeProfile = async (command: Mutation) => {
  profileInFlight.current = command;
  const token = epoch.current; setProfileSaving(true); setProfileError(''); setNotice('');
  try { const out = await api.request<Profile>(command.method, command.path, command.body, undefined, { keepalive: true }); if (epoch.current !== token) return; setProfile(out); setName(out.name); setInstructions(out.instructions); setProfilePending(null); setNotice('协作偏好已保存。'); }
  catch (error) {
   if (epoch.current !== token) return;
   if (error instanceof OrafoApiError && error.status === 409) { const loaded = await loadProfile(token, false); if (epoch.current === token) { setProfilePending(null); setProfileError(loaded ? '资料已在别处更新。已读取新版本，输入仍保留，请核对后保存。' : '资料已在别处更新，新版本尚未读出。输入仍保留，请重新读取。'); } }
   else if (error instanceof OrafoApiError && error.status > 0 && ![502, 503, 504].includes(error.status)) setProfileError('个人资料没有保存，请检查内容后重试。');
   else { setProfilePending(command); setProfileError('保存结果尚未确认。重试会使用同一操作编号。'); }
  } finally { if (epoch.current === token) { profileInFlight.current = null; setProfileSaving(false); } }
 };
 const writeMemory = async (command: Mutation) => {
  memoryInFlight.current = command;
  const token = epoch.current; setMemorySaving(true); setMemoryError(''); setNotice('');
  try {
   await api.request<Memory>(command.method, command.path, command.body, undefined, { keepalive: true }); if (epoch.current !== token) return;
   setMemoryPending(null); setMemoryText(''); setEditing(null); setForgetting(null); setNotice(command.method === 'DELETE' ? '已遗忘。后续请求不再使用这条记忆。' : '个人记忆已更新。'); await loadMemories(token);
  } catch (error) {
   if (epoch.current !== token) return;
   if (error instanceof OrafoApiError && error.status === 409) { const loaded = await loadMemories(token); if (epoch.current === token) { setMemoryPending(null); setMemoryError(memoryWriteConflictMessage(error) + (loaded ? ' 已读取当前记录。' : ' 当前记录尚未读出，请重新读取。')); } }
   else if (error instanceof OrafoApiError && error.status > 0 && ![502, 503, 504].includes(error.status)) setMemoryError('这次记忆操作没有完成，请重新读取并检查内容。');
   else { setMemoryPending(command); setMemoryError('操作结果尚未确认。重试会使用同一编号，不会再新增一条。'); }
  } finally { if (epoch.current === token) { memoryInFlight.current = null; setMemorySaving(false); } }
 };
 const selected = editing ? memories.find(item => item.id === editing.id) : undefined;
 const submitMemory = () => {
  if (editing && !selected) { setMemoryError('这条记忆已改变或被遗忘，请取消编辑并重新选择。'); return; }
  if (selected && !editing?.correct) void writeMemory({ method: 'PATCH', path: `/personal-agent/memories/${selected.id}`, body: { messageId: crypto.randomUUID(), expectedRevision: selected.revision, text: memoryText.trim() } });
  else void writeMemory({ method: 'POST', path: '/personal-agent/memories', body: { id: crypto.randomUUID(), messageId: crypto.randomUUID(), text: memoryText.trim(), ...(selected?.projectId || scope === 'project' && projectId ? { projectId: selected?.projectId ?? projectId } : {}), ...(selected ? { supersedesId: selected.id, supersedesRevision: selected.revision } : {}) } });
 };
 const readLegacy = async () => { if (legacy) return; const token = epoch.current; try { const out = await api.request<{ tasks: LegacyTask[] }>('GET', '/personal-agent'); if (epoch.current === token) setLegacy(out.tasks); } catch { if (epoch.current === token) setLegacyError('旧记录暂时无法读取。'); } };
 const refreshMemories = () => { if (!memoryPending) setMemoryError(''); return loadMemories(epoch.current); };
 const memoryBusy = memoriesLoading || !!memoryReadError || memorySaving || memoryPending !== null;
 const memoryGroups = [
  { key: 'personal', title: '个人通用', items: memories.filter(item => !item.projectId) },
  { key: 'current', title: '当前项目', items: memories.filter(item => !!item.projectId && item.projectId === projectId) },
  { key: 'other', title: '指定项目', items: memories.filter(item => !!item.projectId && item.projectId !== projectId) },
 ].filter(group => group.items.length > 0);
 const memoryKnown = !memoriesLoading && !memoryReadError;
 const searchableCount = memoryKnown ? memories.filter(item => memoryReach(item, projectId) === 'searchable').length : 0;
 const heldCount = memoryKnown ? memories.filter(item => memoryReach(item, projectId) === 'held').length : 0;
 const facts = archiveFacts({ searchable: searchableCount, held: heldCount, projectOpen: !!projectId });
 const lineage = memoryKnown ? correctionLineage(memories) : [];
 if (!namespace) return <p className="pa-note">登录后可以管理自己的创作偏好。</p>;
 return <div className="personal-agent-settings" aria-label="个人智能体设置">
  <header className="pa-identity">
   <span className="pa-mark" aria-hidden="true"><XiaopaiAvatar size={48} /></span>
   <div><h3>{(profile && name.trim()) || '个人智能体'}</h3><p>{archiveHeadline(memoriesLoading ? 'loading' : memoryReadError ? 'error' : 'ready', searchableCount)}</p></div>
  </header>
  {onOpenWorkspace && <button type="button" className="pa-open-workspace" onClick={onOpenWorkspace}>打开个人智能体对话</button>}
  {memoryKnown && <section className="pa-read" aria-label="下一轮怎么用">
   <h4>下一轮怎么用</h4>
   <dl className="pa-facts">
    <div><dt>资料</dt><dd>{facts.profile}</dd></div>
    <div><dt>检索</dt><dd>{facts.search}</dd></div>
    <div><dt>检索不到</dt><dd>{facts.held}</dd></div>
    <div><dt>关掉记忆</dt><dd>{facts.optOut}</dd></div>
    <div><dt>旧对话</dt><dd>{facts.history}</dd></div>
    <div><dt>出图</dt><dd>{facts.image}</dd></div>
    <div><dt>写入</dt><dd>{facts.write}</dd></div>
    <div><dt>更正链</dt><dd>{facts.chain}</dd></div>
   </dl>
   {!!lineage.length && <ol className="pa-lineage">{lineage.map(item => <li key={item.current.id}><p><small>现在 · {reachLabel(item.current, projectId)}</small>{item.current.text}</p>{item.previous ? <p><small>先前 · {reachLabel(item.previous, projectId)}</small>{item.previous.text}</p> : <p><small>先前</small>那条记录已经不在列表里。</p>}</li>)}</ol>}
  </section>}
  <section className="pa-group" aria-label="协作方式">
   <h4>协作方式</h4>
  <form className="pa-profile" onSubmit={event => { event.preventDefault(); if (profile) void writeProfile({ method: 'PATCH', path: '/personal-agent/profile', body: { messageId: crypto.randomUUID(), expectedRevision: profile.revision, name: name.trim(), instructions: instructions.trim() } }); }}>
   <label>称呼<input aria-label="助手名字" maxLength={40} value={name} onChange={event => setName(event.target.value)} disabled={profileLoading || profileSaving || !!profilePending} /></label>
   <label>怎么配合<textarea aria-label="协作偏好" maxLength={2000} rows={3} value={instructions} onChange={event => setInstructions(event.target.value)} placeholder="例如，先给简洁建议，默认用中文交流。" disabled={profileLoading || profileSaving || !!profilePending} /></label>
   <div className="pa-form-foot"><small>用于交流和建议，不能改变操作权限。{profile && ` · 版本 ${profile.revision}`}</small><button type="submit" className="pa-primary" disabled={!profile || profileLoading || profileSaving || !!profilePending || !name.trim()}><Check size={14} />{profileSaving ? '保存中…' : '保存偏好'}</button></div>
  </form>
  </section>
  {(profileError || profilePending) && <div className="pa-error" role="alert"><span>{profileError || "保存结果尚未确认，当前填写已保留。"}</span><button type="button" disabled={profileSaving || profileLoading} onClick={() => profilePending ? void writeProfile(profilePending) : void loadProfile(epoch.current, profile === null)}><RotateCcw size={14} />{profilePending ? '重试原保存' : '重新读取'}</button></div>}
  <section className="pa-group" aria-label="个人记忆"><div className="pa-section-head"><h4>记下的 <span>{memoryKnown ? memories.length : '待读取'} / 256</span></h4><button type="button" disabled={memoriesLoading || memorySaving} onClick={() => void refreshMemories()}><RotateCcw size={13} />刷新</button></div>
   <p className="pa-note">每条后面写着下一轮能不能检索到。个人通用跨项目。项目偏好只在打开那个项目时进入检索。</p>
   <form className="pa-memory-add pa-memory-editor" onSubmit={event => { event.preventDefault(); submitMemory(); }}>
    <textarea aria-label={editing ? '修改个人记忆' : '新增个人记忆'} maxLength={500} rows={2} value={memoryText} onChange={event => setMemoryText(event.target.value)} placeholder="例如，我偏好竖屏、自然光和克制的对白" disabled={memoryBusy} />
    <div className="pa-memory-options"><label>适用范围<select aria-label="记忆适用范围" value={selected?.projectId ? 'project' : editing ? 'personal' : scope} disabled={memoryBusy || !!editing} onChange={event => setScope(event.target.value as 'personal' | 'project')}><option value="personal">个人通用</option>{(projectId || selected?.projectId) && <option value="project">{selected?.projectId && selected.projectId !== projectId ? '原项目' : '当前项目'}</option>}</select></label><div>{editing && <button type="button" disabled={memorySaving || !!memoryPending} onClick={() => { setEditing(null); setMemoryText(''); }}>取消编辑</button>}<button type="submit" className="pa-primary" disabled={memoryBusy || !memoryText.trim() || !editing && memories.length >= 256}><Plus size={14} />{editing?.correct ? '保存更正并替代旧记录' : editing ? '保存修改' : '记住'}</button></div></div>
    {selected && <p className="pa-note">原记录 · 版本 {selected.revision} · {selected.text}{editing?.correct ? '。保存后旧记录停用，保留更正关系。' : ''}</p>}
   </form>
   {memoryReadError && <div className="pa-error" role="alert"><span>{memoryReadError}</span><button type="button" disabled={memorySaving || memoriesLoading} onClick={() => void loadMemories(epoch.current)}>重新读取</button></div>}
   {(memoryError || memoryPending) && <div className="pa-error" role="alert"><span>{memoryError || "操作结果尚未确认，原操作编号已保留。"}</span><button type="button" disabled={memorySaving} onClick={() => memoryPending ? void writeMemory(memoryPending) : void refreshMemories()}>{memoryPending ? '重试原操作' : '重新读取'}</button></div>}
   {memoriesLoading ? <p className="pa-empty" role="status">正在读取记忆…</p> : memories.length ? <div className="pa-memory-groups">{memoryGroups.map(group => <section key={group.key} className="pa-memory-group" aria-label={group.title}><h5>{group.title}</h5><ul className="pa-memories">{group.items.map(item => <li key={item.id} className={item.status === 'inactive' ? 'is-inactive' : ''}><div className="pa-memory-content"><p>{item.text}</p><small>{reachLabel(item, projectId)} · 版本 {item.revision}{item.supersedesId ? ' · 更正记录' : ''}</small><div className="pa-memory-actions"><button type="button" disabled={memoryBusy} onClick={() => { setEditing({ id: item.id, correct: false }); setMemoryText(item.text); }}><Pencil size={13} />编辑</button><button type="button" disabled={memoryBusy || item.status !== 'active'} onClick={() => { setEditing({ id: item.id, correct: true }); setMemoryText(item.text); }}>更正并替代</button><button type="button" disabled={memoryBusy} onClick={() => void writeMemory({ method: 'PATCH', path: `/personal-agent/memories/${item.id}`, body: { messageId: crypto.randomUUID(), expectedRevision: item.revision, status: item.status === 'active' ? 'inactive' : 'active' } })}>{item.status === 'active' ? '停用' : '启用'}</button><button type="button" disabled={memoryBusy} onClick={() => setForgetting(item.id)}><Trash2 size={13} />遗忘</button></div>{forgetting === item.id && <div className="pa-forget-confirm"><p>遗忘后会清除这条记忆，后续请求不再使用。</p><button type="button" disabled={memoryBusy} onClick={() => void writeMemory({ method: 'DELETE', path: `/personal-agent/memories/${item.id}`, body: { messageId: crypto.randomUUID(), expectedRevision: item.revision } })}>确认遗忘</button><button type="button" disabled={memorySaving} onClick={() => setForgetting(null)}>保留</button></div>}</div></li>)}</ul></section>)}</div> : <p className="pa-empty">还没有个人记忆。添加一条明确、长期适用的偏好即可。</p>}
  </section>
  <details className="pa-section pa-legacy" onToggle={event => { if (event.currentTarget.open) void readLegacy(); }}><summary>旧版请求记录 · 只读</summary><p className="pa-note">保留先前请求与回复。这些旧记录不代表当前执行状态；新任务请在个人智能体中查看。</p>{legacyError && <p className="pa-note">{legacyError}</p>}{legacy?.length ? <ul className="pa-tasks">{[...legacy].reverse().map(task => <li key={task.id}><small>{task.projectTitle || '工作室'}</small><p className="pa-task-instruction">{task.instruction}</p><p className="pa-task-reply">{task.reply}</p></li>)}</ul> : legacy && <p className="pa-empty">没有旧版记录。</p>}</details>
  {notice && <p className="pa-notice" role="status">{notice}</p>}
 </div>;
}
