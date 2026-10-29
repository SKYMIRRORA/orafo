import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useSession } from './auth-gate';
import { OrafoApiError } from '@/lib/orafo/http';
import { onSessionScope, sessionIdentity } from '@/lib/orafo/session-scope';
import { shownError } from '@/lib/orafo/shown-error';
import {
  bindLoginContact, contactAddressProblem, contactCodeProblem, contactMethodLabels, getLoginContacts,
  getLoginMethodSettings, getPublicLoginMethods, remainingCodeSeconds, removeLoginContact,
  requestContactBindingCode, saveLoginMethodSettings,
  type ContactCodeReceipt, type ContactMethod, type LoginContact, type LoginMethodSettings, type PublicLoginMethods,
} from '@/lib/orafo/contact-auth';
import type { Session } from '@/lib/orafo/types';
import './login-security.css';

const methods: ContactMethod[] = ['email', 'phone'];

export function LoginMethodSettingsPanel({ accessReady = true }: { accessReady?: boolean }) {
  const { session } = useSession();
  const identity = sessionIdentity(session);
  const [snapshot, setSnapshot] = useState<LoginMethodSettings | null>(null);
  const [email, setEmail] = useState(false), [phone, setPhone] = useState(false);
  const [busy, setBusy] = useState(false), [loading, setLoading] = useState(true);
  const [message, setMessage] = useState('');
  const sequence = useRef(0);
  const initialized = useRef('');
  const reloadButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!session.developer || !accessReady || initialized.current === identity) return;
    initialized.current = identity;
    const turn = ++sequence.current;
    setSnapshot(null); setEmail(false); setPhone(false); setLoading(true); setMessage('');
    getLoginMethodSettings().then(value => {
      if (sequence.current !== turn) return;
      setSnapshot(value); setEmail(value.emailEnabled); setPhone(value.phoneEnabled);
    }, error => { if (sequence.current === turn) setMessage(shownError(error, '登录设置暂时无法读取。')); }).finally(() => { if (sequence.current === turn) setLoading(false); });
  }, [identity, session.developer, accessReady]);
  useEffect(() => {
    const unsubscribe = onSessionScope(scope => { if (scope.identity !== identity || scope.phase !== 'active') { sequence.current++; initialized.current = ''; setSnapshot(null); setMessage('账号已变化，请重新打开管理员登录设置。'); setLoading(false); setBusy(false); } });
    return () => { sequence.current++; initialized.current = ''; unsubscribe(); };
  }, [identity, session.developer]);

  if (!session.developer) return null;
  const dirty = snapshot && (email !== snapshot.emailEnabled || phone !== snapshot.phoneEnabled);
  async function reload() {
    if (busy || loading || !accessReady) return;
    const turn = ++sequence.current;
    setLoading(true); setMessage('');
    try {
      const value = await getLoginMethodSettings();
      if (turn !== sequence.current) return;
      setSnapshot(value); setEmail(value.emailEnabled); setPhone(value.phoneEnabled);
    } catch (error) { if (turn === sequence.current) setMessage(shownError(error, '登录设置暂时无法读取，本页修改已保留。')); }
    finally { if (turn === sequence.current) setLoading(false); }
  }
  async function save(event: FormEvent) {
    event.preventDefault();
    if (!snapshot || busy || loading || !dirty || !accessReady) return;
    const turn = ++sequence.current;
    setBusy(true); setMessage('');
    try {
      const value = await saveLoginMethodSettings({ revision: snapshot.revision, emailEnabled: email, phoneEnabled: phone });
      if (turn !== sequence.current) return;
      setSnapshot(value); setEmail(value.emailEnabled); setPhone(value.phoneEnabled); setMessage('登录方式已保存。');
    } catch (error) {
      if (turn !== sequence.current) return;
      setMessage(error instanceof OrafoApiError && error.status === 409 ? '设置已被其他管理员修改。本页选择已保留，请重新读取后核对。' : error instanceof OrafoApiError && error.status === 0 ? '保存结果暂时无法确认。本页选择已保留，请先重新读取核对。' : shownError(error, '登录设置未保存，本页选择已保留。'));
    } finally { if (turn === sequence.current) setBusy(false); }
  }
  return <section className="login-security login-admin" hidden={!accessReady} aria-labelledby="login-method-settings-title" aria-busy={loading || busy}>
    <header><div><h2 id="login-method-settings-title">管理员登录设置</h2><p>控制整个站点可用的登录方式。邮箱与手机登录初始均关闭。</p></div></header>
    {loading && <p role="status">正在读取登录设置…</p>}
    <form onSubmit={event => void save(event)}>
      {methods.map(method => {
        const enabled = method === 'email' ? email : phone;
        const ready = snapshot?.[method === 'email' ? 'emailReady' : 'phoneReady'] ?? false;
        const reason = snapshot?.[method === 'email' ? 'emailReason' : 'phoneReason'];
        const saved = snapshot?.[method === 'email' ? 'emailEnabled' : 'phoneEnabled'] ?? false;
        const changed = !!snapshot && saved !== enabled;
        return <label className="login-method-setting" key={method}>
          <span><strong>{method === 'email' ? '邮箱验证码登录' : '手机短信登录'}</strong><small>{snapshot ? saved ? ready ? '当前已启用 · 发送服务已配置' : '已保存启用，发送服务未就绪，登录暂不可用' : '当前关闭' : '正在读取当前设置'}</small>{snapshot && !ready && <small className="login-setting-readiness">{reason || '发送服务尚未配置，暂不能启用'}</small>}</span>
          <span className="login-setting-toggle"><input type="checkbox" checked={enabled} disabled={!snapshot || busy || loading || !ready && !enabled} onChange={event => { (method === 'email' ? setEmail : setPhone)(event.target.checked); setMessage(''); }}/><span>{changed ? enabled ? '待启用' : '待关闭' : enabled ? '已启用' : '关闭'}</span></span>
        </label>;
      })}
      <p className="login-security-note">任一登录开关变更都会让所有未使用验证码失效。已登录会话继续有效，账户密码登录始终可用。</p>
      {dirty && <p className="login-settings-dirty" role="status">有未保存的修改。保存后，登录入口才会更新。</p>}
      <div className="login-security-actions"><button type="submit" className="login-security-primary" disabled={!dirty || busy || loading}>{busy ? '正在保存…' : '保存登录设置'}</button>{dirty && <button type="button" disabled={busy || loading} onClick={() => { const turn = sequence.current; setEmail(snapshot!.emailEnabled); setPhone(snapshot!.phoneEnabled); setMessage(''); requestAnimationFrame(() => { if (sequence.current === turn) reloadButton.current?.focus(); }); }}>撤销本页修改</button>}<button ref={reloadButton} type="button" disabled={busy || loading} onClick={() => void reload()}>{dirty ? '重新读取并放弃本页修改' : '重新读取'}</button></div>
    </form>
    {message && <p role="status" className="login-security-message">{message}</p>}
  </section>;
}

export function LoginContactsPanel({ session }: { session: Session }) {
  const identity = sessionIdentity(session), ids = useId();
  const [contacts, setContacts] = useState<LoginContact[] | null>(null);
  const [available, setAvailable] = useState<PublicLoginMethods | null>(null);
  const [loading, setLoading] = useState(true), [busy, setBusy] = useState(false), [loadError, setLoadError] = useState('');
  const [active, setActive] = useState<{ method: ContactMethod; kind: 'bind' | 'remove' } | null>(null);
  const [address, setAddress] = useState(''), [password, setPassword] = useState(''), [code, setCode] = useState('');
  const [receipt, setReceipt] = useState<ContactCodeReceipt | null>(null), [deadline, setDeadline] = useState(0), [clock, setClock] = useState(Date.now());
  const [message, setMessage] = useState(''), [error, setError] = useState('');
  const [entryFocus, setEntryFocus] = useState<'address' | 'password'>('address');
  const [resending, setResending] = useState(false);
  const addressInput = useRef<HTMLInputElement>(null), passwordInput = useRef<HTMLInputElement>(null), codeInput = useRef<HTMLInputElement>(null);
  const trigger = useRef<HTMLButtonElement | null>(null);
  const operation = useRef(0), read = useRef(0);
  const seconds = remainingCodeSeconds(deadline, clock);

  useEffect(() => {
    const turn = ++read.current;
    setContacts(null); setAvailable(null); setLoading(true); setLoadError('');
    Promise.all([getLoginContacts(), getPublicLoginMethods()]).then(([result, enabled]) => {
      if (read.current !== turn) return;
      setContacts(result.items); setAvailable(enabled);
    }, failure => { if (read.current === turn) setLoadError(shownError(failure, '登录与安全信息暂时无法读取。')); }).finally(() => { if (read.current === turn) setLoading(false); });
    const unsubscribe = onSessionScope(scope => {
      if (scope.identity === identity && scope.phase === 'active') return;
      operation.current++; read.current++; setContacts(null); setAvailable(null); setPassword(''); setAddress(''); setCode(''); setReceipt(null); setActive(null); setBusy(false); setLoading(false); setMessage(''); setLoadError('账号已变化，请重新打开个人中心。');
    });
    return () => { operation.current++; read.current++; unsubscribe(); };
  }, [identity]);
  useEffect(() => { if (!deadline) return; const timer = window.setInterval(() => setClock(Date.now()), 1000); return () => window.clearInterval(timer); }, [deadline]);
  useEffect(() => {
    if (!active || busy) return;
    const input = receipt ? codeInput.current : active.kind === 'remove' || entryFocus === 'password' ? passwordInput.current : addressInput.current;
    input?.focus();
  }, [active?.method, active?.kind, receipt?.challengeId, entryFocus, busy]);

  function choose(method: ContactMethod, kind: 'bind' | 'remove', button: HTMLButtonElement) {
    trigger.current = button;
    operation.current++; setActive({ method, kind }); setAddress(''); setPassword(''); setCode(''); setReceipt(null); setDeadline(0); setMessage(''); setError(''); setResending(false); setEntryFocus(kind === 'remove' ? 'password' : 'address');
  }
  function returnToEntry(focus: 'address' | 'password') {
    if (busy) return;
    operation.current++; setReceipt(null); setCode(''); setPassword(''); setError(''); setMessage(''); setEntryFocus(focus); setResending(focus === 'password');
  }
  function closeForm() {
    operation.current++; setActive(null); setPassword(''); setAddress(''); setCode(''); setReceipt(null); setError(''); setMessage('');
    trigger.current?.isConnected && trigger.current.focus();
  }
  async function refresh() {
    if (busy || loading) return;
    const turn = ++read.current;
    setLoading(true); setLoadError('');
    try {
      const [result, enabled] = await Promise.all([getLoginContacts(), getPublicLoginMethods()]);
      if (read.current === turn) { setContacts(result.items); setAvailable(enabled); }
    } catch (failure) { if (read.current === turn) setLoadError(shownError(failure, '登录与安全信息暂时无法读取。')); }
    finally { if (read.current === turn) setLoading(false); }
  }
  async function send() {
    if (!active || busy || seconds > 0 || !available?.[active.method]) return;
    const problem = contactAddressProblem(active.method, address) || (!password ? '请填写当前账户密码' : '');
    if (problem) { setError(problem); (contactAddressProblem(active.method, address) ? addressInput.current : passwordInput.current)?.focus(); return; }
    const turn = ++operation.current;
    setBusy(true); setError(''); setMessage(''); setReceipt(null); setCode('');
    setDeadline(Date.now() + 60_000); setClock(Date.now());
    try {
      const result = await requestContactBindingCode(active.method, address, password);
      if (operation.current !== turn) return;
      setReceipt(result); setDeadline(Date.now() + result.retryAfter * 1000); setClock(Date.now()); setPassword(''); setMessage('验证码已发送，请在五分钟内完成验证。');
    } catch (failure) {
      if (operation.current === turn) {
        if (failure instanceof OrafoApiError && failure.status === 400 && ['contact_verification_failed', 'invalid_argument'].includes(failure.code)) {
          setDeadline(0);
          if (failure.code === 'contact_verification_failed') { setEntryFocus('password'); requestAnimationFrame(() => { if (operation.current === turn) { passwordInput.current?.focus(); passwordInput.current?.select(); } }); }
        }
        setError(shownError(failure, '验证码发送结果无法确认，请稍后再获取。'));
      }
    }
    finally { if (operation.current === turn) setBusy(false); }
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!active || busy) return;
    if (active.kind === 'bind' && !receipt) { await send(); return; }
    const problem = active.kind === 'remove' ? !password ? '请填写当前账户密码' : '' : Date.parse(receipt!.expiresAt) <= Date.now() ? '验证码已过期，请重新获取' : contactCodeProblem(code);
    if (problem) { setError(problem); return; }
    const turn = ++operation.current, method = active.method;
    setBusy(true); setError(''); setMessage('');
    try {
      if (active.kind === 'remove') {
        await removeLoginContact(method, password);
        if (operation.current !== turn) return;
        setContacts(current => current?.filter(contact => contact.method !== method) ?? []); setMessage(`${contactMethodLabels[method]}已解除绑定。`);
      } else {
        const contact = await bindLoginContact(receipt!.challengeId, code);
        if (operation.current !== turn) return;
        setContacts(current => [...(current ?? []).filter(item => item.method !== method), contact]); setMessage(`${contactMethodLabels[method]}已验证并绑定。`);
      }
      setActive(null); setReceipt(null); setPassword(''); setAddress(''); setCode('');
      requestAnimationFrame(() => { if (operation.current === turn && trigger.current?.isConnected) trigger.current.focus(); });
    } catch (failure) { if (operation.current === turn) { setError(shownError(failure, '操作结果暂时无法确认，请先刷新绑定信息后核对。')); requestAnimationFrame(() => { if (operation.current !== turn) return; const input = active.kind === 'remove' ? passwordInput.current : codeInput.current; input?.focus(); input?.select(); }); } }
    finally { if (operation.current === turn) setBusy(false); }
  }
  const existing = contacts?.find(contact => contact.method === active?.method);
  const expired = receipt && Date.parse(receipt.expiresAt) <= clock;
  return <section className="login-security account-surface-card" aria-labelledby={`${ids}-title`} aria-busy={loading || busy}>
    <header><div><h2 id={`${ids}-title`}>登录与安全</h2><p>验证并绑定后，可使用邮箱或手机验证码登录当前账号。</p></div><button type="button" disabled={loading || busy} onClick={() => void refresh()}>刷新</button></header>
    {loading && <p role="status">正在读取登录与安全信息…</p>}
    {loadError && <p role="status" className="login-security-message">{loadError}</p>}
    <div className="login-contact-list">{methods.map(method => {
      const contact = contacts?.find(item => item.method === method);
      return <div key={method} className="login-contact-row"><div><strong>{method === 'email' ? '邮箱' : '手机'}</strong><p>{contacts ? contact?.address || '尚未绑定' : '未读取'}</p><small>{available ? available[method] ? '验证码登录可用' : '此登录方式暂不可用' : '登录方式未读取'}</small></div><div className="login-security-actions"><button type="button" disabled={!contacts || busy || !available?.[method]} onClick={event => choose(method, 'bind', event.currentTarget)}>{contact ? '更换' : '绑定'}</button>{contact && <button type="button" disabled={busy} onClick={event => choose(method, 'remove', event.currentTarget)}>解除绑定</button>}</div></div>;
    })}</div>
    {active && <form className="login-contact-form" onSubmit={event => void submit(event)} noValidate>
      <h3>{active.kind === 'remove' ? '解除绑定' : existing ? '更换' : '绑定'}{contactMethodLabels[active.method]}</h3>
      {existing && <p className="login-security-note">当前绑定：{existing.address}。{active.kind === 'remove' ? '解除后仍可使用账户密码登录。' : '新地址验证成功后才替换当前绑定。'}</p>}
      {active.kind === 'bind' && !receipt && <><p className="login-security-note">{resending ? '重新发送前，请再次验证当前账户密码。' : '先核对新地址并验证当前账户密码，再接收验证码。'}</p><label htmlFor={`${ids}-address`}>新{contactMethodLabels[active.method]}<input ref={addressInput} id={`${ids}-address`} type={active.method === 'email' ? 'email' : 'tel'} autoComplete={active.method === 'email' ? 'email' : 'tel'} spellCheck={false} value={address} maxLength={254} data-voice-ignore disabled={busy} placeholder={active.method === 'email' ? 'name@example.com' : '13800138000 或含国家区号的号码'} onChange={event => { operation.current++; setAddress(event.target.value); setCode(''); setError(''); setMessage(''); }}/></label></>}
      {!receipt && <label htmlFor={`${ids}-password`}>当前账户密码<input ref={passwordInput} id={`${ids}-password`} type="password" autoComplete="current-password" data-voice-ignore value={password} disabled={busy} onChange={event => setPassword(event.target.value)}/></label>}
      {active.kind === 'bind' && receipt && <><div className="login-code-destination"><div><small>验证码已发送至</small><strong>{address.trim()}</strong></div><button type="button" disabled={busy} onClick={() => returnToEntry('address')}>修改地址</button></div><div className="login-security-code-row"><label htmlFor={`${ids}-code`}>验证码<input ref={codeInput} id={`${ids}-code`} autoComplete="one-time-code" inputMode="numeric" data-voice-ignore pattern="[0-9]{6}" maxLength={6} value={code} disabled={busy || !!expired || !available?.[active.method]} onChange={event => setCode(event.target.value.replace(/\D/g, ''))}/></label><button type="button" disabled={busy || seconds > 0 || !available?.[active.method]} onClick={() => returnToEntry('password')}>{seconds > 0 ? `${seconds} 秒后重发` : '重新获取'}</button></div>{expired && <p className="login-security-message" role="status">验证码已过期，请重新获取。</p>}<p className="login-security-note">验证码只用于本次地址验证。重新获取时需要再次验证账户密码。</p></>}
      {active.kind === 'bind' && !available?.[active.method] && <p role="status" className="login-security-message">此登录方式暂不可用，当前输入已保留。请稍后刷新后重试。</p>}
      {error && <p role="alert" className="login-security-message">{error}</p>}
      <div className="login-security-actions"><button className="login-security-primary" type="submit" disabled={busy || active.kind === 'bind' && (!!expired || !available?.[active.method] || !receipt && seconds > 0)}>{busy ? receipt || active.kind === 'remove' ? '正在验证…' : '正在发送…' : active.kind === 'remove' ? '确认解除绑定' : receipt ? '验证并绑定' : seconds > 0 ? `${seconds} 秒后重发` : resending ? '重新发送验证码' : '获取验证码'}</button><button type="button" disabled={busy} onClick={closeForm}>取消</button></div>
    </form>}
    {message && <p role="status" className="login-security-message">{message}</p>}
    <p className="login-security-note">显示名称与登录绑定相互独立。邮箱或手机验证码仅登录已绑定账号；注册新账号请使用账户名与密码。</p>
  </section>;
}
