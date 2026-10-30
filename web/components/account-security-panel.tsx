import { useEffect, useRef, useState } from 'react';
import { cacheScopeKey, useCacheScope } from '@/lib/orafo/cache';
import { OrafoApiError } from '@/lib/orafo/http';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { parsePendingAccountSecurity, readAccountSecurityReceipt, readAccountSessions, writeAccountSecurity, type AccountSecurityReceipt, type AccountSessions, type PendingAccountSecurity } from '@/lib/orafo/account-security';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import type { Session } from '@/lib/orafo/types';
import { EditorDraftStatus } from './editor-draft-status';
import './account-security-panel.css';

export function AccountSecurityPanel({ session }: { session: Session }) {
  const scope = useCacheScope();
  if (!scope || scope.actorId !== session.user.id || scope.workspaceId !== session.workspace.id) return <section className="account-security account-surface-card" aria-label="账户安全"><h2>账户安全</h2><p role="status">正在核对当前账户的安全操作权限。</p></section>;
  const proof = cacheScopeKey(scope);
  // Passwords and browser sessions belong to the account across workspaces.
  // Switching workspace must not hide an unresolved original command.
  const namespace = JSON.stringify([scope.authorityId, scope.dataEpoch, scope.actorId]);
  return <SecurityEditor key={proof} identity={`${session.workspace.id}:${session.user.id}`} namespace={namespace} />;
}

function SecurityEditor({ identity, namespace }: { identity: string; namespace: string }) {
  // This journal contains only identity metadata. Passwords never enter durable drafts.
  const journal = useEditorDraft([namespace, 'account-security-command'], parsePendingAccountSecurity);
  // Unlike editable drafts, every unconfirmed command from another window is
  // still an account-wide original. It must block a new command immediately.
  function pendingCommand(snapshot = journal.client.getSnapshot()) {
    return snapshot.value ?? snapshot.alternatives[0]?.value ?? null;
  }
  const pending = pendingCommand(journal.snapshot);
  const [sessions, setSessions] = useState<AccountSessions | null>(null);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [readProblem, setReadProblem] = useState('');
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [revokeTarget, setRevokeTarget] = useState<string | null>(null);
  const alive = useRef(true), locked = useRef(false), readVersion = useRef(0);
  const submittedPassword = useRef<string | null>(null);
  useEffect(() => { alive.current = true; return () => { alive.current = false; readVersion.current++; }; }, []);
  const current = (initial: ReturnType<typeof getSessionScope>) => {
    const latest = getSessionScope();
    return alive.current && latest.phase === 'active' && latest.identity === identity && latest.generation === initial.generation;
  };
  async function reload() {
    const ticket = ++readVersion.current, initial = getSessionScope();
    setLoading(true); setReadProblem('');
    try { const result = await readAccountSessions(); if (ticket === readVersion.current && current(initial)) setSessions(result); }
    catch (error) { if (ticket === readVersion.current && current(initial)) setReadProblem(error instanceof OrafoApiError && error.status === 404 ? '当前服务尚未提供账户安全接口，请更新服务后重新读取。' : '登录会话未读到，已保留当前输入。可以只重新读取。'); }
    finally { if (ticket === readVersion.current && current(initial)) setLoading(false); }
  }
  useEffect(() => { void reload(); }, []);
  function clearOriginal(original: PendingAccountSecurity) {
    const snapshot = journal.client.getSnapshot();
    if (snapshot.value === null) {
      const choice = snapshot.alternatives.find(row => row.value.requestId === original.requestId && row.value.kind === original.kind);
      // Explicitly acknowledge only the foreign metadata whose original GET
      // just succeeded. Other unresolved window records remain available.
      if (choice) journal.client.restore(choice.id);
    }
    const value = journal.client.getSnapshot().value;
    if (value?.requestId === original.requestId && value.kind === original.kind) journal.client.setValue(null);
  }
  function finish(original: PendingAccountSecurity, receipt: AccountSecurityReceipt) {
    clearOriginal(original);
    if (original.kind === 'password' && submittedPassword.current === original.requestId) {
      setCurrentPassword(''); setNewPassword(''); setConfirmation(''); submittedPassword.current = null;
    }
    setRevokeTarget(null);
    setProblem(`${receipt.kind === 'password' ? '密码已修改' : '撤销已完成'}，已撤销 ${receipt.revokedSessions} 个其他网页登录。当前登录保留。`);
    void reload();
  }
  async function recover() {
    journal.client.refresh();
    const original = pendingCommand();
    if (locked.current || !original) return;
    locked.current = true; setBusy(true); setProblem(''); const initial = getSessionScope();
    try { const receipt = await readAccountSecurityReceipt(original); if (current(initial)) finish(original, receipt); }
    catch (error) { if (current(initial)) setProblem(error instanceof OrafoApiError && error.status === 404 ? '尚未读到原操作结果，原编号仍保留。请继续核对；这里不会重新发送或生成新编号。' : '原操作结果暂未确认，原编号仍保留。请在原账户重新查询。'); }
    finally { locked.current = false; if (alive.current) setBusy(false); }
  }
  async function submit(kind: PendingAccountSecurity['kind']) {
    journal.client.refresh();
    if (locked.current || pendingCommand()) return;
    if (kind === 'password') {
      const bytes = (value: string) => new TextEncoder().encode(value).length;
      if (!currentPassword || bytes(currentPassword) > 72 || bytes(newPassword) < 10 || bytes(newPassword) > 72 || newPassword === currentPassword || newPassword !== confirmation) {
        setProblem('请填写当前密码和不同的新密码，新密码须为10至72字节，并确认两次输入一致。'); return;
      }
    }
    locked.current = true; setBusy(true); setProblem(''); const initial = getSessionScope();
    const original: PendingAccountSecurity = { requestId: crypto.randomUUID(), kind };
    journal.client.setValue(original);
    if (!journal.client.getSnapshot().saved) {
      clearOriginal(original); setProblem('原操作编号未能保存在本浏览器，本次没有发送。请保留当前输入，恢复浏览器存储后再试。'); locked.current = false; setBusy(false); return;
    }
    if (kind === 'password') submittedPassword.current = original.requestId;
    try {
      const receipt = await writeAccountSecurity(original, kind === 'password' ? { currentPassword, newPassword } : revokeTarget ? { targetSessionId: revokeTarget } : {});
      if (current(initial)) finish(original, receipt);
    } catch (error) {
      if (!current(initial)) return;
      if (error instanceof OrafoApiError && (error.status === 400 && error.code === 'invalid_argument' || error.status === 429 && error.code === 'rate_limited')) { clearOriginal(original); setProblem(`${error.message}。输入仍保留。`); }
      else setProblem('操作结果尚未确认，已保留原编号。请只查询原操作结果，避免重复修改。');
    } finally { locked.current = false; if (alive.current) setBusy(false); }
  }
  const disabled = busy || !!pending;
  const otherCount = sessions?.sessions.filter(row => !row.current).length ?? 0;
  return <section className="account-security account-surface-card" aria-labelledby="account-security-heading">
    <header><div><h2 id="account-security-heading">账户安全</h2><p>修改密码，查看和撤销本人其他网页登录。</p></div><button type="button" className="account-text-button" disabled={loading || busy} onClick={() => void reload()}>{loading ? '正在读取…' : '重新读取会话'}</button></header>
    <EditorDraftStatus snapshot={journal.snapshot} onRestore={disabled ? undefined : id => journal.client.restore(id)} />
    {pending && <aside className="account-security-pending"><p>有一项{pending.kind === 'password' ? '密码修改' : '会话撤销'}结果待核对。原操作编号：<code>{pending.requestId}</code></p><button type="button" className="account-text-button" disabled={busy} onClick={() => void recover()}>查询原操作结果</button><p>恢复记录仅含操作编号，不保存密码，也不会自动发送。</p></aside>}
    {problem && <p className="account-security-message" role="status">{problem}</p>}
    <form onSubmit={event => { event.preventDefault(); void submit('password'); }}>
      <h3>修改密码</h3><div className="account-security-passwords">
        <label>当前密码<input type="password" autoComplete="current-password" value={currentPassword} disabled={disabled} onChange={event => setCurrentPassword(event.target.value)} required /></label>
        <label>新密码<input type="password" autoComplete="new-password" value={newPassword} disabled={disabled} onChange={event => setNewPassword(event.target.value)} required /></label>
        <label>确认新密码<input type="password" autoComplete="new-password" value={confirmation} disabled={disabled} onChange={event => setConfirmation(event.target.value)} required /></label>
      </div><p>新密码10至72字节。保存后撤销其他网页登录，当前登录保留；访问密钥请在上方单独管理。</p><button type="submit" className="account-text-button" disabled={disabled}>{busy ? '正在处理…' : '核对当前密码并修改'}</button>
    </form>
    <div className="account-security-sessions" aria-busy={loading}><div className="account-security-session-heading"><h3>本人网页登录</h3><button type="button" className="account-text-button" disabled={disabled || !sessions || !otherCount} onClick={() => setRevokeTarget('')}>撤销其他网页登录</button></div>
      {readProblem && <p role="status">{readProblem}</p>}
      {!sessions && loading && <p role="status">正在读取本人会话。</p>}
      {sessions && !sessions.sessions.length && <p>当前未读到有效的网页登录，请重新核对登录状态。</p>}
      {sessions?.sessions.map(row => <div className="account-security-session" key={row.id}><div><strong>{row.current ? '当前网页登录' : '其他网页登录'}</strong><p>建立于 {new Date(row.createdAt).toLocaleString('zh-CN')}，有效至 {new Date(row.expiresAt).toLocaleString('zh-CN')}</p><p>工作室 {row.workspaceId} · 会话 {row.id}</p></div>{!row.current && <button type="button" className="account-text-button" disabled={disabled} onClick={() => setRevokeTarget(row.id)}>撤销此登录</button>}</div>)}
      {sessions?.truncated && <p>仅显示最近100个有效会话；撤销其他网页登录会处理本人全部其他会话。</p>}
      {revokeTarget !== null && <div className="account-security-confirm"><p>{revokeTarget ? '撤销选中的网页登录？该浏览器需要重新登录。' : '撤销本人所有其他网页登录？这些浏览器需要重新登录。'}当前登录保留。</p><button type="button" className="account-text-button" disabled={disabled} onClick={() => void submit('revoke_sessions')}>确认撤销</button><button type="button" className="account-text-button" disabled={busy} onClick={() => setRevokeTarget(null)}>取消</button></div>}
    </div>
    <p className="account-security-recovery">忘记密码时，可以在登录页使用已绑定且已启用的邮箱或手机号验证码登录来恢复账户访问。验证码登录不会直接重置密码；联系渠道在上方管理。</p>
  </section>;
}
