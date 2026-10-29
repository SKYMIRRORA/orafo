import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { acceptInvitation, accountFormError, inspectInvitation, readInviteToken, ROLE_LABEL, type InvitationPreview } from "@/lib/orafo/account-access";
import { shownError } from "@/lib/orafo/shown-error";
import { invitationJoinUncertain } from '@/lib/orafo/account-access-state';
import "./account-access.css";

export default function InviteAccept() {
  const [hash, setHash] = useState(location.hash);
  const token = useMemo(() => readInviteToken(hash), [hash]);
  const target = useMemo(() => ({ token }), [token]);
  const currentTarget = useRef(target); currentTarget.current = target;
  const [previewState, setPreviewState] = useState<{ target: typeof target; value: InvitationPreview | null }>({ target, value: null });
  const preview = previewState.target === target ? previewState.value : null;
  const [error, setError] = useState(token ? "" : "邀请链接不完整");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [mode, setMode] = useState<'existing' | 'new'>('existing');
  const [uncertain, setUnknown] = useState(false);
  const [priorSubmission, setPriorSubmission] = useState(false);
  const unknown = uncertain || priorSubmission;
  const [version, setVersion] = useState(0);
  const mounted = useRef(true);
  const pendingAcceptance = useRef<{ target: typeof target } | null>(null);
  const unresolvedAcceptance = useRef(false);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  useEffect(() => { const changed = () => setHash(location.hash); window.addEventListener('hashchange', changed); return () => window.removeEventListener('hashchange', changed); }, []);
  const isCurrent = () => mounted.current && currentTarget.current === target && readInviteToken(location.hash) === target.token;

  useEffect(() => {
    setPreviewState({ target, value: null }); setName(''); setPassword(''); setConfirm(''); setBusy(false); setUnknown(false);
    setPriorSubmission(Boolean(pendingAcceptance.current && pendingAcceptance.current.target !== target) || unresolvedAcceptance.current);
    setError(token ? '' : '邀请链接不完整');
  }, [target]);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    inspectInvitation(token).then((next) => { if (!cancel && isCurrent()) setPreviewState({ target, value: next }); }).catch((reason) => { if (!cancel && isCurrent()) setError(shownError(reason, "邀请链接无效")); });
    return () => { cancel = true; };
  }, [target, version]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!preview || preview.status !== 'active' || unknown) return;
    const invalid = accountFormError(name, password, mode === 'existing' ? password : confirm);
    if (invalid || busy || !token) {
      setError(invalid);
      return;
    }
    setBusy(true);
    setError("");
    const submission = { target }; pendingAcceptance.current = submission;
    try {
      await acceptInvitation({ token, name, password, accountMode: mode }, isCurrent);
      if (isCurrent()) location.assign("/");
      else if (mounted.current) { unresolvedAcceptance.current = true; setPriorSubmission(true); }
    } catch (reason) {
      if (!mounted.current) return;
      if (!isCurrent()) { unresolvedAcceptance.current = true; setPriorSubmission(true); return; }
      const uncertain = invitationJoinUncertain(reason);
      unresolvedAcceptance.current = uncertain;
      setUnknown(uncertain);
      setError(uncertain ? '加入结果尚未确认。请先用原账号返回登录核对，不要重新注册或要求重发邀请。' : shownError(reason, '本次加入未完成，请核对账号或邀请状态。'));
      setBusy(false);
    } finally {
      if (pendingAcceptance.current === submission) pendingAcceptance.current = null;
      if (isCurrent()) setBusy(false);
    }
  }

  const closed = preview && preview.status !== "active";
  return <main className="auth-screen"><form className="auth-card" onSubmit={submit}>
    <h1>加入工作室</h1>
    {priorSubmission && <p className="auth-error" role="alert">原邀请的加入结果需用原账号登录核对。当前邀请不会自动提交。</p>}
    {!preview && !error && <p>正在确认邀请</p>}
    {preview && <p>{preview.workspaceName} 邀请你以{ROLE_LABEL[preview.role] ?? "成员"}加入。</p>}
    {closed && <p className="invite-status" role="status">{preview.status === 'expired' ? '这份邀请已过期。请联系所有者重新发送，或返回登录。' : preview.status === 'used' ? '这份邀请已被使用。若你已加入，请返回登录；否则联系所有者确认。' : preview.status === 'revoked' ? '这份邀请已被撤销。请联系所有者确认后再试。' : '这份邀请已经结束。若你已提交加入，请先返回登录核对；否则联系所有者确认。'}</p>}
    <div className="account-invite-mode" role="group" aria-label="加入账号方式"><button type="button" aria-pressed={mode === 'existing'} disabled={busy || unknown} onClick={() => { setMode('existing'); setConfirm(''); }}>已有账号</button><button type="button" aria-pressed={mode === 'new'} disabled={busy || unknown} onClick={() => { setMode('new'); setConfirm(''); }}>新建账号</button></div>
    <p className="invite-status">{mode === 'existing' ? '填写原登录名称与密码，不会另建账号。' : '为新账号设置登录名称与密码。密码仅用于本次加入，不保存在本机恢复记录。'}</p>
    <label className="auth-field"><span>登录名称</span><input autoFocus autoComplete="username" value={name} onChange={(event) => setName(event.target.value)} disabled={!preview || !!closed || busy || unknown} /></label>
    <label className="auth-field"><span>密码</span><input type="password" autoComplete={mode === 'existing' ? 'current-password' : 'new-password'} value={password} onChange={(event) => setPassword(event.target.value)} disabled={!preview || !!closed || busy || unknown} /></label>
    {mode === 'new' && <label className="auth-field"><span>再输一次密码</span><input type="password" autoComplete="new-password" value={confirm} onChange={(event) => setConfirm(event.target.value)} disabled={!preview || !!closed || busy || unknown} /></label>}
    {error && <p className="auth-error" role="alert">{error}</p>}
    {error && token && <button type="button" className="account-invite-retry" disabled={busy} onClick={() => setVersion(value => value + 1)}>重新核对原邀请</button>}
    <button type="submit" className="primary-button auth-submit" disabled={!preview || !!closed || busy || unknown}>{busy ? "正在加入…" : mode === 'existing' ? '验证并加入' : '创建账号并加入'}</button>
    <a className="account-invite-login" href="/">{unknown ? '返回登录核对' : '返回登录'}</a>
  </form></main>;
}
