import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { toast } from 'sonner';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from './ui/alert-dialog';
import { FunctionHelp } from './function-help';
import { OrafoApiError } from '@/lib/orafo/http';
import { shownError } from '@/lib/orafo/shown-error';
import { formatConsoleTime } from '@/lib/orafo/platform-console';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { ROLE_LABEL, accessKeyNameError, createInvitation, issueAccessKey, listAccessKeys, listInvitations, listMembers, readOriginalAccessKey, readOriginalInvitation, readOriginalMember, revokeAccessKey, revokeInvitation, updateMember, type AccessKey, type AccessKeyCreation, type CreatedInvitation, type InvitationRow, type InviteRole, type WorkspaceMember } from '@/lib/orafo/account-access';
import { AccountAccessFence, accountInvitationEnded, accountKeyEnded, assertAccountCreateMetadata, clearAccountCreateIntent, definiteAccountCreateRejection, filterMembers, isLastActiveOwner, loadAccountCreateIntent, ordinaryMemberRoles, storeAccountCreateIntent, type AccountCreateIntent } from '@/lib/orafo/account-access-state';
import './account-access.css';

type Props = { open: boolean; owner: boolean; onOpenChange: (open: boolean) => void };
type ReadState<T> = { data: T[] | null; loading: boolean; error: string };
const subscribeScope = (listener: () => void) => onSessionScope(() => listener());
const failure = (error: unknown, fallback: string) => shownError(error, fallback);
function useScopedValue<T,>(key: string | null, initial: T) {
  const [state, setState] = useState({ key, value: initial });
  const value = state.key === key ? state.value : initial;
  const set = (next: T | ((previous: T) => T)) => setState(previous => ({ key, value: typeof next === 'function' ? (next as (previous: T) => T)(previous.key === key ? previous.value : initial) : next }));
  return [value, set] as const;
}
function useAccountDialog(open: boolean, owner: boolean) {
  const scope = useSyncExternalStore(subscribeScope, getSessionScope, getSessionScope), parts = scope.identity?.split(':');
  const ready = open && scope.phase === 'active' && parts?.length === 2;
  const base = ready ? `${scope.identity}:${scope.generation}:${owner}` : null;
  const frame = useMemo(() => { const id = crypto.randomUUID(), key = base ? `${base}:${id}` : null, fence = new AccountAccessFence(); fence.enter(key); return { id, key, fence, active: true }; }, [base, open]);
  const currentFrame = useRef(frame); currentFrame.current = frame;
  useEffect(() => { frame.active = true; frame.fence.enter(frame.key); return () => { frame.active = false; frame.fence.retire(); }; }, [frame]);
  const [busy, setBusy] = useScopedValue(frame.key, false);
  const current = (token: ReturnType<AccountAccessFence['capture']>) => currentFrame.current === frame && frame.fence.current(token) && getSessionScope().generation === scope.generation && getSessionScope().phase === 'active';
  // Closing is also allowed while identity is being checked, but only for this
  // open lifetime. A retired primitive/confirmation must never close its successor.
  const live = () => open && frame.active && currentFrame.current === frame && getSessionScope().generation === scope.generation;
  const begin = (channel: string) => { const token = frame.fence.mutate([channel]); if (!token || !current(token)) return null; setBusy(true); return token; };
  const end = (token: ReturnType<AccountAccessFence['capture']>) => { if (current(token)) { frame.fence.finish(token); setBusy(false); } };
  return { ...frame, ready: Boolean(ready), owner: Boolean(ready && owner), identity: { workspaceId: parts?.[0] ?? '', actorId: parts?.[1] ?? '' }, live, current, begin, end, busy };
}
type Context = ReturnType<typeof useAccountDialog>;
function useAccountList<T>(context: Context, channel: string, loadRows: () => Promise<T[]>, enabled = true) {
  const [state, setState] = useScopedValue<ReadState<T>>(context.key, { data: null, loading: false, error: '' });
  const load = async () => {
    if (!context.ready || !enabled) return;
    const token = context.fence.read(channel); setState(previous => ({ ...previous, loading: true, error: '' }));
    try { const data = await loadRows(); if (context.current(token) && context.fence.accepts(token)) setState({ data, loading: false, error: '' }); }
    catch (error) { if (context.current(token) && context.fence.accepts(token)) setState(previous => ({ ...previous, loading: false, error: failure(error, '暂时无法读取，请重试。') })); }
  };
  useEffect(() => { void load(); }, [context.key, enabled]);
  const commit = (update: (rows: T[]) => T[]) => setState(previous => ({ data: update(previous.data ?? []), loading: false, error: '' }));
  const stop = () => setState(previous => ({ ...previous, loading: false }));
  return { ...state, load, commit, stop };
}
function useAccountIntent(context: Context, kind: AccountCreateIntent['kind'], enabled: boolean) {
  const [state, setState] = useScopedValue<{ ready: boolean; pending: AccountCreateIntent | null; error: string }>(context.key, { ready: false, pending: null, error: '' });
  useEffect(() => {
    if (!context.ready || !enabled) return;
    try { setState({ ready: true, pending: loadAccountCreateIntent(context.identity, kind), error: '' }); }
    catch (error) { setState({ ready: true, pending: null, error: failure(error, '原请求记录暂时无法读取，已暂停新建。') }); }
  }, [context.key, enabled]);
  const remember = (intent: AccountCreateIntent) => { try { const pending = storeAccountCreateIntent(intent); setState({ ready: true, pending, error: '' }); return true; } catch (error) { setState(previous => ({ ...previous, error: failure(error, '浏览器无法保留原请求，尚未提交。') })); return false; } };
  const forget = (intent: AccountCreateIntent) => { try { clearAccountCreateIntent(intent); setState({ ready: true, pending: null, error: '' }); return true; } catch (error) { setState(previous => ({ ...previous, error: failure(error, '原请求记录尚未清理，请先核对它。') })); return false; } };
  return { ...state, remember, forget };
}
function useCreatedResultFocus(context: Context, id: string | undefined, visible = true) {
  const content = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (!context.ready || !visible || !id) return;
    const token = context.fence.capture(), input = content.current;
    if (!input?.isConnected || !context.current(token)) return;
    input.focus({ preventScroll: true });
    if (input.isConnected && context.current(token)) input.closest('.account-secret')?.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' });
  }, [context.key, id, visible]);
  return content;
}
function ListFeedback({ loading, error, empty, name, children, onRetry }: { loading: boolean; error: string; empty: boolean; name: string; children?: ReactNode; onRetry: () => void }) {
  return <>{loading && <p className="account-access-note" role="status">正在读取{name}…</p>}{error && <div className="account-access-error" role="alert"><span>{error}</span><button type="button" onClick={onRetry}>重读{name}</button></div>}{!loading && !error && empty && <p className="account-access-note">当前没有符合条件的{name}。</p>}{children}</>;
}
function Confirmation({ open, title, children, action, busy, onConfirm, onCancel }: { open: boolean; title: string; children: ReactNode; action: string; busy: boolean; onConfirm: () => void; onCancel: () => void }) {
  return <AlertDialog open={open} onOpenChange={next => { if (!next && !busy) onCancel(); }}><AlertDialogContent className="account-access-confirm"><AlertDialogHeader><AlertDialogTitle>{title}</AlertDialogTitle><AlertDialogDescription asChild><div>{children}</div></AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={busy} onClick={onCancel}>返回检查</AlertDialogCancel><AlertDialogAction disabled={busy} onClick={event => { event.preventDefault(); onConfirm(); }}>{busy ? '正在核对…' : action}</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>;
}
function keyState(key: AccessKey) { return key.revokedAt ? '已停用' : accountKeyEnded(key) ? '已过期' : key.scope === 'read' ? '只读' : '可写'; }
function keyMetadata(value: AccessKeyCreation): AccessKey { const { token: _token, replayed: _replayed, ...metadata } = value; return metadata; }

export function AccessKeyDialog(props: Props) {
  const context = useAccountDialog(props.open, props.owner), keys = useAccountList(context, 'keys', listAccessKeys), journal = useAccountIntent(context, 'key', context.ready);
  const [name, setName] = useScopedValue(context.key, ''), [scope, setScope] = useScopedValue<'read' | 'write'>(context.key, 'read');
  const [query, setQuery] = useScopedValue(context.key, ''), [status, setStatus] = useScopedValue(context.key, 'active');
  const [issued, setIssued] = useScopedValue<AccessKeyCreation | null>(context.key, null), [recovered, setRecovered] = useScopedValue<AccessKey | null>(context.key, null);
  const issuedContent = useCreatedResultFocus(context, issued?.token ? issued.id : undefined);
  const [error, setError] = useScopedValue(context.key, ''), [notice, setNotice] = useScopedValue(context.key, '');
  const [target, setTarget] = useScopedValue<AccessKey | null>(context.key, null), [closing, setClosing] = useScopedValue(context.key, false);
  const [continueTarget, setContinueTarget] = useScopedValue<string | null>(context.key, null);
  useEffect(() => { setIssued(null); }, [context.key]);
  const merge = (value: AccessKey) => keys.commit(rows => [value, ...rows.filter(row => row.id !== value.id)]);
  async function recover(intent: AccountCreateIntent, token: ReturnType<AccountAccessFence['capture']>) {
    try {
      const value = await readOriginalAccessKey(intent.clientRequestId);
      if (!context.current(token)) return;
      assertAccountCreateMetadata(intent, value); merge(value); setRecovered(value);
      if (accountKeyEnded(value)) { journal.forget(intent); setNotice('原密钥已停用或过期，可以重新明确签发。'); }
      else if (issued?.id === value.id && issued.token) { journal.forget(intent); setNotice('已核对原密钥，密钥内容仍只在本页显示。'); }
      else setNotice('原密钥已签发，但密钥内容无法再次读取。请先停用这把原密钥，再签发新密钥。');
    } catch (reason) { if (context.current(token)) setError(`${failure(reason, '原请求仍未确认。')} 请保留原请求编号继续核对，不会重新签发。`); }
  }
  async function issue() {
    if (!context.owner || !journal.ready || journal.pending || journal.error || issued?.token) return;
    const invalid = accessKeyNameError(name); if (invalid) { setError(invalid); return; }
    const token = context.begin('keys'); if (!token) return;
    const intent: AccountCreateIntent = { version: 1, kind: 'key', ...context.identity, clientRequestId: crypto.randomUUID(), name: name.trim(), scope };
    if (!journal.remember(intent)) { context.end(token); return; }
    keys.stop(); setError(''); setNotice('');
    try {
      const value = await issueAccessKey(intent.name, intent.scope, intent.clientRequestId);
      if (!context.current(token)) return;
      assertAccountCreateMetadata(intent, value); merge(keyMetadata(value)); setName('');
      if (value.token) { setIssued(value); journal.forget(intent); setNotice('密钥已签发，请在关闭前保存。'); }
      else { setRecovered(value); setNotice('已核对原密钥，原密钥内容不会再次返回。请停用原密钥后再签发。'); }
    } catch (reason) {
      if (!context.current(token)) return;
      if (definiteAccountCreateRejection(reason)) { journal.forget(intent); setError(failure(reason, '本次签发被拒绝，输入已保留。')); }
      else if (reason instanceof OrafoApiError && reason.status === 409) setError('原请求存在参数或身份冲突，请保留原编号核对，不会重新签发。');
      else await recover(intent, token);
    } finally { context.end(token); }
  }
  async function readPending() { if (!journal.pending) return; const token = context.begin('keys'); if (!token) return; keys.stop(); setError(''); try { await recover(journal.pending, token); } finally { context.end(token); } }
  async function revoke() {
    if (!target) return; const item = target, token = context.begin('keys'); if (!token) return; keys.stop(); setError('');
    try {
      let value: AccessKey;
      try { if (!await revokeAccessKey(item.id)) throw new Error('停用结果尚未确认。'); value = { ...item, revokedAt: new Date().toISOString() }; }
      catch (reason) { if (!context.current(token)) return; value = await readOriginalAccessKey(item.id); if (!accountKeyEnded(value)) throw reason; }
      if (!context.current(token)) return;
      merge(value); if (issued?.id === item.id) setIssued(null); if (journal.pending?.clientRequestId === item.id) journal.forget(journal.pending);
      setTarget(null); setRecovered(null); setNotice('这把密钥已停用，使用它的脚本需要重新配置凭据。');
    } catch (reason) { if (context.current(token)) setError(`${failure(reason, '停用结果尚未确认。')} 请重新读取这把原密钥后再决定。`); }
    finally { context.end(token); }
  }
  async function copySecret() { if (!issued?.token) return; try { await navigator.clipboard.writeText(issued.token); toast.success('密钥已复制，请妥善保存'); } catch { setError('复制失败，可以选择密钥内容手动保存。'); } }
  const close = () => { if (!context.live() || context.busy) return; if (issued?.token) setClosing(true); else props.onOpenChange(false); };
  const rows = (keys.data ?? []).filter(key => (status === 'all' || (status === 'active') === !accountKeyEnded(key)) && (!query.trim() || [key.name, key.id].some(value => value.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))));
  return <Dialog key={context.id} open={props.open} onOpenChange={next => { if (context.live()) { if (next) props.onOpenChange(true); else close(); } }}><DialogContent className="account-access-dialog" showCloseButton={false} onEscapeKeyDown={event => { if (context.busy || issued?.token) { event.preventDefault(); close(); } }} onPointerDownOutside={event => { if (context.busy || issued?.token) { event.preventDefault(); close(); } }}>
    <DialogHeader className="account-admin-header"><div><DialogTitle>访问密钥</DialogTitle><FunctionHelp topic="access-keys" /><button type="button" className="account-admin-close" aria-label="关闭密钥管理" disabled={context.busy} onClick={close}>关闭</button></div><DialogDescription>这里只显示你本人在当前工作室的密钥。工作室密钥总额度由服务端核对。</DialogDescription></DialogHeader>
    <div className="account-admin-body">
      {!context.ready && <p role="status">正在核对当前账号与工作室…</p>}{error && <p className="account-access-error" role="alert">{error}</p>}{notice && <p className="account-access-notice" role="status">{notice}</p>}{journal.error && <p className="account-access-error" role="alert">{journal.error}</p>}
      {issued?.token && <section className="account-secret" aria-label="新密钥只显示一次"><strong>请保存这次签发的密钥</strong><input ref={issuedContent} readOnly aria-label="新签发的密钥" value={issued.token} /><button type="button" onClick={() => void copySecret()}>复制密钥</button><button type="button" disabled={context.busy} onClick={() => setContinueTarget(issued.id)}>我已保存，继续</button><p>关闭或继续签发后不能再次查看，请先保存这次密钥。复制不会自动解除下一次签发限制。</p></section>}
      {journal.pending && <section className="account-access-pending" aria-label="待核对密钥请求"><strong>原签发请求待核对</strong><code>{journal.pending.clientRequestId}</code><button type="button" disabled={context.busy} onClick={() => void readPending()}>核对原密钥</button>{recovered && !accountKeyEnded(recovered) && <button type="button" disabled={context.busy} onClick={() => setTarget(recovered)}>停用原密钥</button>}</section>}
      <section aria-label="本人密钥"><div className="account-admin-section"><h3>已有密钥</h3><button type="button" disabled={!context.ready || context.busy || keys.loading} onClick={() => void keys.load()}>刷新密钥</button></div><div className="account-admin-filters"><input aria-label="搜索密钥" value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索名称或编号" /><select aria-label="密钥状态" value={status} onChange={event => setStatus(event.target.value)}><option value="active">有效密钥</option><option value="ended">已停用或过期</option><option value="all">全部状态</option></select></div><div className="account-access-list" aria-label="已有密钥"><ListFeedback loading={keys.loading} error={keys.error} empty={keys.data !== null && rows.length === 0} name="密钥" onRetry={() => void keys.load()}>{rows.map(key => <div className="account-access-row" key={key.id}><div><strong>{key.name}</strong><small>{keyState(key)} · {formatConsoleTime(key.expiresAt)} 到期</small><small className="account-access-id">{key.id}</small></div>{!accountKeyEnded(key) && <button type="button" disabled={context.busy} onClick={() => setTarget(key)}>停用</button>}</div>)}</ListFeedback></div></section>
      <form className="account-access-form" onSubmit={event => { event.preventDefault(); void issue(); }}><h3>签发新密钥</h3><p className="account-access-note">密钥以你的身份访问当前工作室，30 天后失效。只读密钥不能写入。</p><label>名称<input aria-label="密钥名称" data-voice-ignore maxLength={40} value={name} onChange={event => setName(event.target.value)} disabled={!context.owner || context.busy || !!journal.pending} /></label><label>权限<select aria-label="密钥权限" value={scope} onChange={event => setScope(event.target.value === 'write' ? 'write' : 'read')} disabled={!context.owner || context.busy || !!journal.pending}><option value="read">只读</option><option value="write">可写</option></select></label><div className="account-access-actions"><button type="submit" className="primary-button" disabled={!context.owner || context.busy || !journal.ready || !!journal.pending || !!journal.error || !!issued?.token}>{context.busy ? '正在处理…' : '签发密钥'}</button></div>{!props.owner && <p className="account-access-note">只有所有者可以签发新密钥。你仍可以停用自己名下的密钥。</p>}</form>
    </div>
    <Confirmation open={context.ready && !!target} title={`停用密钥「${target?.name}」？`} action="确认停用密钥" busy={context.busy} onCancel={() => setTarget(null)} onConfirm={() => void revoke()}><p>使用这把密钥的脚本将不能继续访问当前工作室。原作品、任务和费用记录保留。</p></Confirmation>
    <Confirmation open={context.ready && closing} title="密钥已经妥善保存？" action="我已保存，关闭" busy={false} onCancel={() => { if (context.live()) setClosing(false); }} onConfirm={() => { if (!context.live() || !context.current(context.fence.capture()) || !closing || !issued?.token) return; setIssued(null); setClosing(false); props.onOpenChange(false); }}><p>关闭后不能再次查看这次密钥。需要更换时，可以停用原密钥后重新签发。</p></Confirmation>
    <Confirmation open={context.ready && !!issued?.token && continueTarget === issued.id} title="这次密钥已经保存？" action="确认已保存，继续" busy={context.busy} onCancel={() => setContinueTarget(null)} onConfirm={() => { if (!context.current(context.fence.capture()) || !issued?.token || continueTarget !== issued.id) return; setIssued(null); setContinueTarget(null); setNotice('已确认保存这次密钥。新输入已保留，需要再次签发时请明确提交。'); }}><p>确认后只清除此窗口的一次性密钥内容，不会停用原密钥，也不会自动签发下一把。尚未保存请返回检查。</p></Confirmation>
  </DialogContent></Dialog>;
}

type MemberChange = { person: WorkspaceMember; role?: InviteRole; disabled?: boolean };
export function WorkspaceTeamDialog(props: Props) {
  const context = useAccountDialog(props.open, props.owner), members = useAccountList(context, 'members', listMembers), invitations = useAccountList(context, 'invitations', listInvitations, context.owner), journal = useAccountIntent(context, 'invitation', context.owner);
  const [tabState, setTab] = useScopedValue(context.key, 'members'), tab = context.owner ? tabState : 'members';
  const [query, setQuery] = useScopedValue(context.key, ''), [memberStatus, setMemberStatus] = useScopedValue(context.key, 'active'), [roleFilter, setRoleFilter] = useScopedValue(context.key, 'all');
  const [role, setRole] = useScopedValue<InviteRole>(context.key, 'viewer'), [inviteStatus, setInviteStatus] = useScopedValue(context.key, 'active');
  const [created, setCreated] = useScopedValue<CreatedInvitation | null>(context.key, null), [recovered, setRecovered] = useScopedValue<InvitationRow | null>(context.key, null);
  const createdContent = useCreatedResultFocus(context, created?.acceptPath ? created.invitation.id : undefined, context.owner && tab === 'invitations');
  const [error, setError] = useScopedValue(context.key, ''), [notice, setNotice] = useScopedValue(context.key, '');
  const [change, setChange] = useScopedValue<MemberChange | null>(context.key, null), [withdrawTarget, setWithdrawTarget] = useScopedValue<InvitationRow | null>(context.key, null), [closing, setClosing] = useScopedValue(context.key, false);
  const [continueTarget, setContinueTarget] = useScopedValue<string | null>(context.key, null);
  useEffect(() => { setCreated(null); }, [context.key]);
  const mergeInvitation = (value: InvitationRow) => invitations.commit(rows => [value, ...rows.filter(row => row.id !== value.id)]);
  async function recover(intent: AccountCreateIntent, token: ReturnType<AccountAccessFence['capture']>) {
    try {
      const value = await readOriginalInvitation(intent.clientRequestId);
      if (!context.current(token) || !context.owner) return;
      assertAccountCreateMetadata(intent, value); mergeInvitation(value); setRecovered(value);
      if (accountInvitationEnded(value)) { journal.forget(intent); setNotice(value.status === 'used' ? '原邀请已使用，请在成员列表核对加入者。' : '原邀请已结束，可以重新明确创建。'); }
      else if (created?.invitation.id === value.id && created.acceptPath) { journal.forget(intent); setNotice('已核对原邀请，链接仍只在本页显示。'); }
      else setNotice('原邀请已创建，原链接不能再次读取。请先收回这份邀请，再创建新邀请。');
    } catch (reason) { if (context.current(token)) setError(`${failure(reason, '原邀请尚未确认。')} 请保留原请求编号继续核对，不会重新创建。`); }
  }
  async function invite() {
    if (!context.owner || !journal.ready || journal.pending || journal.error || created?.acceptPath) return;
    const token = context.begin('invitations'); if (!token) return;
    const intent: AccountCreateIntent = { version: 1, kind: 'invitation', ...context.identity, clientRequestId: crypto.randomUUID(), role, expiresInHours: 72 };
    if (!journal.remember(intent)) { context.end(token); return; }
    invitations.stop(); setError(''); setNotice('');
    try {
      const value = await createInvitation(intent.role, intent.clientRequestId);
      if (!context.current(token) || !context.owner) return;
      assertAccountCreateMetadata(intent, value.invitation); mergeInvitation(value.invitation);
      if (value.acceptPath) { setCreated(value); journal.forget(intent); setNotice('邀请已创建，请保存并发送这次链接。'); }
      else { setRecovered(value.invitation); setNotice('已核对原邀请，原链接不会再次返回。请先收回原邀请再创建。'); }
    } catch (reason) {
      if (!context.current(token)) return;
      if (definiteAccountCreateRejection(reason)) { journal.forget(intent); setError(failure(reason, '本次邀请被拒绝。')); }
      else if (reason instanceof OrafoApiError && reason.status === 409) setError('原请求存在参数或身份冲突，请保留原编号核对，不会重新创建。');
      else await recover(intent, token);
    } finally { context.end(token); }
  }
  async function readPending() { if (!journal.pending || !context.owner) return; const token = context.begin('invitations'); if (!token) return; invitations.stop(); setError(''); try { await recover(journal.pending, token); } finally { context.end(token); } }
  async function saveMember() {
    if (!change || !context.owner) return; const frozen = change, token = context.begin('members'); if (!token) return; members.stop(); setError('');
    const patch = { ...(frozen.role ? { role: frozen.role } : {}), ...(frozen.disabled === undefined ? {} : { disabled: frozen.disabled }), expectedRevision: frozen.person.revision };
    try {
      let value: WorkspaceMember;
      try { value = await updateMember(frozen.person.id, patch); }
      catch (reason) {
        if (!context.current(token)) return;
        const latest = await readOriginalMember(frozen.person.id).catch(() => null);
        if (!context.current(token)) return;
        if (latest) members.commit(rows => rows.map(row => row.id === latest.id ? latest : row));
        if (!latest || frozen.role && latest.role !== frozen.role || frozen.disabled !== undefined && latest.disabled !== frozen.disabled) throw reason;
        value = latest;
      }
      if (!context.current(token)) return;
      members.commit(rows => rows.map(row => row.id === value.id ? value : row)); setChange(null);
      setNotice(frozen.role ? `已核对${value.name}的角色：${ROLE_LABEL[value.role]}。` : value.disabled ? `${value.name}已停用，原内容与任务记录保留。` : `${value.name}已恢复，需重新登录并按需签发新密钥。`);
    } catch (reason) { if (context.current(token)) { setChange(null); setError(`${failure(reason, '成员设置结果尚未确认。')} 请重新读取原成员，再选择要修改的内容。`); } }
    finally { context.end(token); }
  }
  async function withdraw() {
    if (!withdrawTarget || !context.owner) return; const target = withdrawTarget, token = context.begin('invitations'); if (!token) return; invitations.stop(); setError('');
    try {
      let value: InvitationRow;
      try { await revokeInvitation(target.id); value = { ...target, status: 'revoked' }; }
      catch (reason) { if (!context.current(token)) return; value = await readOriginalInvitation(target.id); if (!accountInvitationEnded(value)) throw reason; }
      if (!context.current(token)) return;
      mergeInvitation(value); if (created?.invitation.id === target.id) setCreated(null); if (journal.pending?.clientRequestId === target.id) journal.forget(journal.pending);
      setWithdrawTarget(null); setRecovered(null); setNotice(value.status === 'used' ? '原邀请已被使用，请改在成员列表管理对应成员。' : '原邀请已收回，旧链接不能再加入工作室。');
    } catch (reason) { if (context.current(token)) setError(`${failure(reason, '收回结果尚未确认。')} 请核对这份原邀请，不会重新创建。`); }
    finally { context.end(token); }
  }
  async function copyLink() { if (!created?.acceptPath) return; try { await navigator.clipboard.writeText(new URL(created.acceptPath, location.origin).toString()); toast.success('邀请链接已复制'); } catch { setError('复制失败，可以选择链接手动保存。'); } }
  const close = () => { if (!context.live() || context.busy) return; if (created?.acceptPath) setClosing(true); else props.onOpenChange(false); };
  const rows = filterMembers(members.data ?? [], query, memberStatus, roleFilter), inviteRows = (invitations.data ?? []).filter(value => inviteStatus === 'all' || value.status === inviteStatus);
  const title = change?.role ? `将「${change.person.name}」改为${ROLE_LABEL[change.role]}？` : change?.disabled ? `停用成员「${change.person.name}」？` : `恢复成员「${change?.person.name}」？`;
  return <Dialog key={context.id} open={props.open} onOpenChange={next => { if (context.live()) { if (next) props.onOpenChange(true); else close(); } }}><DialogContent className="account-access-dialog account-team-dialog" showCloseButton={false} onEscapeKeyDown={event => { if (context.busy || created?.acceptPath) { event.preventDefault(); close(); } }} onPointerDownOutside={event => { if (context.busy || created?.acceptPath) { event.preventDefault(); close(); } }}>
    <DialogHeader className="account-admin-header"><div><DialogTitle>工作室成员</DialogTitle><FunctionHelp topic="team" /><button type="button" className="account-admin-close" aria-label="关闭成员管理" disabled={context.busy} onClick={close}>关闭</button></div><DialogDescription>查看成员身份，按原版本确认角色与访问权限。所有者身份不在此移交。</DialogDescription></DialogHeader>
    <div className="account-admin-body">
      {!context.ready && <p role="status">正在核对当前账号与工作室…</p>}{!props.owner && <p className="account-access-note">你可以查看成员；邀请与成员设置由所有者管理。</p>}
      {error && <p className="account-access-error" role="alert">{error}</p>}{notice && <p className="account-access-notice" role="status">{notice}</p>}
      <div className="account-admin-tabs" role="tablist" aria-label="成员管理分区" onKeyDown={event=>{if(!context.owner||!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const next=event.key==='Home'?'members':event.key==='End'?'invitations':tab==='members'?'invitations':'members';setTab(next);event.currentTarget.querySelector<HTMLButtonElement>(`[data-member-tab="${next}"]`)?.focus()}}><button type="button" role="tab" id={`member-tab-${context.id}`} data-member-tab="members" aria-controls={`member-panel-${context.id}`} tabIndex={tab==='members'?0:-1} aria-selected={tab === 'members'} onClick={() => setTab('members')}>成员{members.data ? ` ${members.data.length}` : ''}</button>{context.owner && <button type="button" role="tab" id={`invite-tab-${context.id}`} data-member-tab="invitations" aria-controls={`invite-panel-${context.id}`} tabIndex={tab==='invitations'?0:-1} aria-selected={tab === 'invitations'} onClick={() => setTab('invitations')}>邀请</button>}</div>
      {tab === 'members' ? <section role="tabpanel" id={`member-panel-${context.id}`} aria-labelledby={`member-tab-${context.id}`} aria-label="成员管理列表"><div className="account-admin-section"><h3>工作室成员</h3><button type="button" disabled={context.busy || members.loading || !context.ready} onClick={() => void members.load()}>刷新成员</button></div><div className="account-admin-filters"><input aria-label="搜索成员" placeholder="搜索名称或成员编号" value={query} onChange={event => setQuery(event.target.value)} /><select aria-label="成员状态" value={memberStatus} onChange={event => setMemberStatus(event.target.value)}><option value="active">已启用</option><option value="disabled">已停用</option><option value="all">全部状态</option></select><select aria-label="筛选成员角色" value={roleFilter} onChange={event => setRoleFilter(event.target.value)}><option value="all">全部角色</option>{Object.entries(ROLE_LABEL).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></div><div className="account-access-list" aria-label="成员"><ListFeedback loading={members.loading} error={members.error} empty={members.data !== null && rows.length === 0} name="成员" onRetry={() => void members.load()}>{rows.map(person => <div className="account-access-row" key={person.id}><div><strong>{person.name}{person.userId === context.identity.actorId && <span className="account-self">本人</span>}</strong><small>{ROLE_LABEL[person.role]}{person.disabled ? ' · 已停用' : ' · 已启用'}</small><small className="account-access-id">{person.id}</small></div>{context.owner && <div className="account-access-actions">{ordinaryMemberRoles(person).length > 0 ? <select aria-label={`${person.name}的角色`} value={person.role} disabled={context.busy || person.disabled} onChange={event => { const next = event.target.value as InviteRole; if (next !== person.role && ordinaryMemberRoles(person).includes(next)) setChange({ person: { ...person }, role: next }); }}>{ordinaryMemberRoles(person).map(value => <option key={value} value={value}>{ROLE_LABEL[value]}</option>)}</select> : <span className="account-access-note">所有者身份只读</span>}<button type="button" disabled={context.busy || isLastActiveOwner(person, members.data ?? [])} title={isLastActiveOwner(person, members.data ?? []) ? '必须保留至少一位启用的所有者' : undefined} onClick={() => setChange({ person: { ...person }, disabled: !person.disabled })}>{person.disabled ? '恢复' : '停用'}</button></div>}</div>)}</ListFeedback></div><p className="account-access-note">角色变更与停用均会重新核对原版本。最后一位启用的所有者不能停用。</p></section> : <section role="tabpanel" id={`invite-panel-${context.id}`} aria-labelledby={`invite-tab-${context.id}`} aria-label="工作室邀请">
        {journal.error && <p className="account-access-error" role="alert">{journal.error}</p>}{created?.acceptPath && <section className="account-secret" aria-label="新邀请链接只显示一次"><strong>请保存并发送这次邀请链接</strong><input ref={createdContent} readOnly aria-label="邀请链接" value={new URL(created.acceptPath, location.origin).toString()} /><button type="button" onClick={() => void copyLink()}>复制链接</button><button type="button" disabled={context.busy} onClick={() => setContinueTarget(created.invitation.id)}>我已保存，继续</button><p>链接只在这次创建后显示，请仅发送给要邀请的人。继续前请先保存，复制不会自动解除下一次创建限制。</p></section>}
        {journal.pending && <section className="account-access-pending" aria-label="待核对邀请请求"><strong>原创建请求待核对</strong><code>{journal.pending.clientRequestId}</code><button type="button" disabled={context.busy} onClick={() => void readPending()}>核对原邀请</button>{recovered?.status === 'active' && <button type="button" disabled={context.busy} onClick={() => setWithdrawTarget(recovered)}>收回原邀请</button>}</section>}
        <div className="account-admin-section"><h3>邀请记录</h3><button type="button" disabled={context.busy || invitations.loading} onClick={() => void invitations.load()}>刷新邀请</button></div><label className="account-admin-filter-label">状态<select aria-label="邀请状态" value={inviteStatus} onChange={event => setInviteStatus(event.target.value)}><option value="active">可使用</option><option value="used">已使用</option><option value="revoked">已收回</option><option value="expired">已过期</option><option value="all">全部状态</option></select></label><div className="account-access-list" aria-label="邀请"><ListFeedback loading={invitations.loading} error={invitations.error} empty={invitations.data !== null && inviteRows.length === 0} name="邀请" onRetry={() => void invitations.load()}>{inviteRows.map(value => <div className="account-access-row" key={value.id}><div><strong>{ROLE_LABEL[value.role]}邀请</strong><small>{{ active: '可使用', used: '已使用', revoked: '已收回', expired: '已过期' }[value.status]} · {formatConsoleTime(value.expiresAt)} 到期</small><small className="account-access-id">{value.id}</small></div>{value.status === 'active' && <button type="button" disabled={context.busy} onClick={() => setWithdrawTarget(value)}>收回</button>}</div>)}</ListFeedback></div><p className="account-access-note">最近最多 500 条邀请，有效邀请占用名额。新邀请的角色与名额以工作室当前套餐核对。</p>
        <form className="account-access-form" onSubmit={event => { event.preventDefault(); void invite(); }}><h3>邀请新成员</h3><label>加入角色<select aria-label="邀请角色" value={role} onChange={event => setRole(event.target.value as InviteRole)} disabled={context.busy || !!journal.pending}><option value="viewer">查看</option><option value="reviewer">审核</option><option value="editor">编辑</option></select></label><p className="account-access-note">链接 72 小时内可使用一次。这里只生成链接，不会自动向任何人发送。</p><div className="account-access-actions"><button type="submit" className="primary-button" disabled={!context.owner || context.busy || !journal.ready || !!journal.pending || !!journal.error || !!created?.acceptPath}>{context.busy ? '正在处理…' : '生成邀请链接'}</button></div></form>
      </section>}
    </div>
    <Confirmation open={context.owner && !!change} title={title} action={change?.role ? '确认更改角色' : change?.disabled ? '确认停用成员' : '确认恢复成员'} busy={context.busy} onCancel={() => setChange(null)} onConfirm={() => void saveMember()}>{change?.role ? <p>角色从{ROLE_LABEL[change.person.role]}改为{ROLE_LABEL[change.role]}，按当前读取的成员版本保存。所有者身份保持。</p> : change?.disabled ? <p>该成员将失去当前工作室的访问权限，旧会话和本人在此工作室的密钥会失效。原作品、任务与费用回执保留，不会因此取消生成或退款。</p> : <p>恢复后需要重新登录；先前的密钥不会恢复，需按当前权限重新签发。</p>}</Confirmation>
    <Confirmation open={context.owner && !!withdrawTarget} title={`收回这份${withdrawTarget ? ROLE_LABEL[withdrawTarget.role] : ''}邀请？`} action="确认收回邀请" busy={context.busy} onCancel={() => setWithdrawTarget(null)} onConfirm={() => void withdraw()}><p>旧链接将不能再使用。已经加入的成员不受影响，请在成员列表另行管理。</p></Confirmation>
    <Confirmation open={context.owner && closing} title="邀请链接已经保存？" action="我已保存，关闭" busy={false} onCancel={() => { if (context.live()) setClosing(false); }} onConfirm={() => { if (!context.live() || !context.current(context.fence.capture()) || !closing || !created?.acceptPath) return; setCreated(null); setClosing(false); props.onOpenChange(false); }}><p>关闭后不能重新读取这次链接。需要新链接时，请先收回原邀请再创建。</p></Confirmation>
    <Confirmation open={context.owner && !!created?.acceptPath && continueTarget === created.invitation.id} title="这次邀请链接已经保存？" action="确认已保存，继续" busy={context.busy} onCancel={() => setContinueTarget(null)} onConfirm={() => { if (!context.current(context.fence.capture()) || !created?.acceptPath || continueTarget !== created.invitation.id) return; setCreated(null); setContinueTarget(null); setNotice('已确认保存这次邀请链接。角色选择已保留，需要下一份邀请时请明确创建。'); }}><p>确认后只清除此窗口的一次性链接，不会收回原邀请，也不会自动创建下一份。尚未保存请返回检查。</p></Confirmation>
  </DialogContent></Dialog>;
}
