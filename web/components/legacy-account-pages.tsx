"use client";

import { useEffect, useRef, useState } from 'react';
import { ArrowUpRight, Coins, Copy, Gem, HardDrive, HelpCircle, KeyRound, Mail, RefreshCw, Settings2, Users } from 'lucide-react';
import { toast } from 'sonner';
import { getBilling, formatCredits, type BillingAccount } from '@/lib/orafo/billing';
import { api } from '@/lib/orafo/http';
import { shownError } from '@/lib/orafo/shown-error';
import type { Session } from '@/lib/orafo/types';
import { AccessKeyDialog, WorkspaceTeamDialog } from './account-access';
import './account-card-theme.css';
import './account-center.css';
import './storage-space.css';
import './legacy-account-pages.css';

function useAccount(session: Session) {
 const [account, setAccount] = useState<BillingAccount | null>(null);
 const [error, setError] = useState(false), [loading, setLoading] = useState(true), [version, setVersion] = useState(0);
 useEffect(() => {
  let active = true;
  setAccount(null); setError(false); setLoading(true);
  getBilling().then(value => { if (active) setAccount(value); }, () => { if (active) setError(true); }).finally(() => { if (active) setLoading(false); });
  return () => { active = false; };
 }, [session.workspace.id, session.user.id, version]);
 return { account, error, loading, refresh: () => setVersion(value => value + 1) };
}
const known = (value: number | undefined) => value !== undefined && Number.isFinite(value) && value >= 0 ? formatCredits(value) : '—';
function bytes(value: number | undefined) {
 if (value === undefined || !Number.isSafeInteger(value) || value < 0) return '—';
 if (value === 0) return '0 MiB';
 if (value < 1024 * 1024) return '小于 1 MiB';
 const gib = value >= 1024 * 1024 * 1024;
 return `${(value / (gib ? 1024 ** 3 : 1024 ** 2)).toLocaleString('zh-CN', { maximumFractionDigits: 1 })} ${gib ? 'GiB' : 'MiB'}`;
}

/** Uses existing session and billing reads without assuming a profile-edit API. */
export function LegacyAccountCenter({ session, onSettings, onStorage, onAssets, onMessages, onHelp, onBilling }: {
 session: Session; onSettings: () => void; onStorage: () => void; onAssets: () => void; onMessages: () => void; onHelp: () => void; onBilling: (tab: 'membership' | 'topup' | 'manage') => void;
}) {
 const state = useAccount(session), account = state.account;
 const [panel, setPanel] = useState<'team' | 'keys' | null>(null);
 const tier = account?.plans.find(item => item.id === account.subscription?.tier);
 const copy = async () => { try { await navigator.clipboard.writeText(session.user.id); toast.success('账户 ID 已复制'); } catch { toast.error('复制失败，可以选择账户 ID 手动复制'); } };
 return <main className="account-center account-card-surface" aria-label="个人中心">
  <header className="account-heading"><div><p>账号与工作室</p><h1>个人中心</h1><p className="account-heading-description">查看账户、积分与创作空间。</p></div><div className="account-heading-actions"><button className="account-text-button" aria-label="刷新账户信息" disabled={state.loading} onClick={state.refresh}><RefreshCw size={16}/></button><button className="account-text-button" onClick={onSettings}><Settings2 size={16}/>工作室设置</button></div></header>
  <section className="account-identity-card account-surface-card" aria-label="账户资料"><div className="account-profile"><span className="legacy-account-avatar" aria-hidden="true"><i><b>··</b><em>⌣</em></i></span><div><h2>{session.user.name}</h2><p>{session.workspace.name}<span>{session.role === 'owner' ? '所有者' : session.role === 'editor' ? '编辑' : '只读成员'}</span></p></div></div><div className="account-id"><span>账户 ID</span><code>{session.user.id}</code><button aria-label="复制账户 ID" onClick={() => void copy()}><Copy size={15}/></button></div></section>
  {state.error && <div className="account-read-error" role="status"><span>账户信息暂时无法读取。</span><button onClick={state.refresh}>重新读取</button></div>}
  <section className="account-resources" aria-label="工作室账户资源" aria-busy={state.loading}>
   <div className="account-resource account-resource-membership account-surface-hero"><div className="account-resource-title"><h2><Gem size={16}/>会员</h2><button onClick={() => onBilling('membership')}>查看方案<ArrowUpRight size={14}/></button></div><strong>{account ? tier ? `${tier.name}会员` : '尚未开通会员' : state.loading ? '读取中…' : '未读取'}</strong><p>{account?.subscription ? `${new Date(account.subscription.endsAt).toLocaleDateString('zh-CN')} 到期` : '按创作需要选择合适的方案'}</p><button className="account-inline-button" onClick={() => onBilling('manage')}>订阅与订单<ArrowUpRight size={14}/></button></div>
   <div className="account-resource account-surface-card"><div className="account-resource-title"><h2><Coins size={16}/>积分余额</h2><button onClick={() => onBilling('topup')}>充值<ArrowUpRight size={14}/></button></div><strong>{known(account?.balance)}<small> 点</small></strong><dl className="account-credit-details"><div><dt>会员积分</dt><dd>{known(account?.subscriptionCredits)}</dd></div><div><dt>充值积分</dt><dd>{known(account?.topupCredits)}</dd></div><div><dt>今日与体验积分</dt><dd>{known(account?.allowanceCredits)}</dd></div></dl></div>
   <div className="account-resource account-surface-card"><div className="account-resource-title"><h2><HardDrive size={16}/>工作室存储</h2><button onClick={onStorage}>管理空间<ArrowUpRight size={14}/></button></div><strong>{bytes(account?.capacity?.storageUsedBytes)}<small> 已占用</small></strong><p>上传预留 {bytes(account?.capacity?.storageReservedBytes)} · 生效上限 {bytes(account?.capacity?.storageBytesEffective)}</p><button className="account-inline-button" onClick={onAssets}>浏览资产<ArrowUpRight size={14}/></button></div>
  </section>
  <section className="account-workspace" aria-labelledby="legacy-account-workspace"><div className="account-section-title"><h2 id="legacy-account-workspace">工作室</h2><p>成员与访问权限统一管理。</p></div><div className="account-management-list"><button className="account-surface-card" onClick={() => setPanel('team')}><Users size={20}/><span><strong>工作室成员</strong><small>查看成员与角色</small></span><ArrowUpRight size={16}/></button><button className="account-surface-card" onClick={() => setPanel('keys')}><KeyRound size={20}/><span><strong>访问密钥</strong><small>{session.role === 'owner' ? '查看密钥与授权范围' : '仅所有者可以管理密钥'}</small></span><ArrowUpRight size={16}/></button></div></section>
  <section className="account-support"><div className="account-section-title"><h2>创作与支持</h2><p>查看消息，或查找使用说明。</p></div><div className="account-links"><button className="account-surface-card" onClick={onMessages}><Mail size={18}/>消息<ArrowUpRight size={14}/></button><button className="account-surface-card" onClick={onHelp}><HelpCircle size={18}/>帮助与反馈<ArrowUpRight size={14}/></button><button className="account-surface-card" onClick={onSettings}><Settings2 size={18}/>工作室设置<ArrowUpRight size={14}/></button></div></section>
  <AccessKeyDialog open={panel === 'keys'} owner={session.role === 'owner'} onOpenChange={open => { if (!open) setPanel(null); }}/><WorkspaceTeamDialog open={panel === 'team'} owner={session.role === 'owner'} onOpenChange={open => { if (!open) setPanel(null); }}/>
 </main>;
}

type StoredFile = { id: string; name: string; mimeType: string; size: number; projectId: string; projectName: string; projectStatus: string; createdAt: string };
type FilePage = { scope: { workspaceId: string; includesArchived: boolean }; items: StoredFile[]; nextCursor?: string; filtered: { count: number; bytes: number }; summary: { usedBytes: number; reservedBytes: number; limitBytes: number; fileCount: number; asOf: string } };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
function checkedFiles(value: FilePage, workspace: string) {
 if (value?.scope?.workspaceId !== workspace || !Array.isArray(value.items) || !value.summary || !value.filtered || ![value.summary.usedBytes, value.summary.reservedBytes, value.summary.limitBytes, value.summary.fileCount, value.filtered.count, value.filtered.bytes].every(amount => Number.isSafeInteger(amount) && amount >= 0) || (value.nextCursor !== undefined && typeof value.nextCursor !== 'string') || !value.items.every(item => item && uuid.test(item.id) && uuid.test(item.projectId) && typeof item.name === 'string' && typeof item.projectName === 'string' && typeof item.mimeType === 'string' && typeof item.projectStatus === 'string' && Number.isSafeInteger(item.size) && item.size >= 0)) throw new Error('文件范围暂时无法核对，请重新读取。');
 return value;
}

/** Registered-file reads only; upload and asset actions stay in their existing page. */
export function LegacyStorageSpace({ session, onAssets, onOpenProject }: { session: Session; onAssets: () => void; onOpenProject: (id: string) => void }) {
 const account = useAccount(session);
 const [query, setQuery] = useState(''), [media, setMedia] = useState('all'), [filter, setFilter] = useState({ query: '', media: 'all' });
 const [version, setVersion] = useState(0), [page, setPage] = useState<FilePage | null>(null), [rows, setRows] = useState<StoredFile[]>([]), [loading, setLoading] = useState(true), [error, setError] = useState(''), [more, setMore] = useState(false);
 const generation = useRef(0), moreLock = useRef(false);
 const load = (cursor = '') => { const params = new URLSearchParams({ limit: '50', order: 'size', media: filter.media, query: filter.query }); if (cursor) params.set('cursor', cursor); return api.request<FilePage>('GET', `/storage/files?${params}`).then(value => checkedFiles(value, session.workspace.id)); };
 useEffect(() => {
  const current = ++generation.current;
  setPage(null); setRows([]); setLoading(true); setError(''); setMore(false); moreLock.current = false;
  load().then(value => { if (current === generation.current) { setPage(value); setRows(value.items); } }, failure => { if (current === generation.current) setError(shownError(failure, '文件列表暂时无法读取。')); }).finally(() => { if (current === generation.current) setLoading(false); });
  return () => { generation.current++; };
 }, [session.workspace.id, session.user.id, filter, version]);
 const loadMore = async () => {
  if (!page?.nextCursor || moreLock.current || loading) return;
  const current = generation.current;
  moreLock.current = true; setMore(true); setError('');
  try { const value = await load(page.nextCursor); if (current === generation.current) { setPage(value); setRows(previous => { const ids = new Set(previous.map(item => item.id)); return [...previous, ...value.items.filter(item => !ids.has(item.id))]; }); } }
  catch (failure) { if (current === generation.current) setError(shownError(failure, '后续文件暂时无法读取，已保留当前列表。')); }
  finally { if (current === generation.current) { moreLock.current = false; setMore(false); } }
 };
 const capacity = account.account?.capacity;
 const used = capacity?.storageUsedBytes, reserved = capacity?.storageReservedBytes, limit = capacity?.storageBytesEffective;
 const measured = [used, reserved, limit].every(value => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0) && Number.isSafeInteger(used! + reserved!);
 const available = measured ? Math.max(0, limit! - used! - reserved!) : undefined;
 const usedPercent = measured ? limit! > 0 ? Math.min(100, used! / limit! * 100) : used! > 0 ? 100 : 0 : 0;
 const reservedPercent = measured ? limit! > 0 ? Math.min(100 - usedPercent, reserved! / limit! * 100) : reserved! > 0 ? 100 - usedPercent : 0 : 0;
 return <main className="storage-space account-card-surface" aria-label="存储空间">
  <header className="storage-heading"><div><p>{session.workspace.name}</p><h1>存储空间</h1><p>查看工作室占用与已登记原件。</p></div><button type="button" className="storage-text-button" onClick={onAssets}><ArrowUpRight size={16}/>管理资产</button></header>
  <section className="storage-capacity account-surface-card" aria-label="存储概况"><div className="legacy-storage-quota"><span><HardDrive size={18}/>工作室空间</span><strong>{bytes(used)}<small> / {bytes(limit)}</small></strong></div><div className="legacy-storage-meter" role="img" aria-label={measured ? `已占用 ${bytes(used)}，上传预留 ${bytes(reserved)}` : '存储信息尚未读取'}><i style={{ width: `${usedPercent}%` }}/><i className="is-reserved" style={{ width: `${reservedPercent}%` }}/></div><dl className="legacy-storage-stats"><div><dt>已占用</dt><dd>{bytes(used)}</dd></div><div><dt>上传预留</dt><dd>{bytes(reserved)}</dd></div><div><dt>可用空间</dt><dd>{bytes(available)}</dd></div></dl>{measured && used! + reserved! > limit! && <p className="storage-warning" role="status">占用与上传预留已超过生效上限，请先核对空间。</p>}{account.error && <p role="status">空间信息暂时无法读取。<button onClick={account.refresh}>重新读取</button></p>}</section>
  <section className="storage-files legacy-storage-files account-surface-card" aria-label="已登记原件"><div className="legacy-storage-list-heading"><div><h2>已登记原件</h2><p>{page ? `共 ${known(page.filtered.count)} 个符合条件的文件 · ${bytes(page.filtered.bytes)}` : '按名称或类型查找工作室文件'}</p></div><button aria-label="刷新文件列表" disabled={loading} onClick={() => { setVersion(value => value + 1); account.refresh(); }}><RefreshCw size={16}/></button></div><form className="legacy-storage-filter" onSubmit={event => { event.preventDefault(); setFilter({ query: query.trim(), media }); }}><input aria-label="搜索原件" value={query} maxLength={256} onChange={event => setQuery(event.target.value)} placeholder="按文件名称搜索"/><select aria-label="原件类型" value={media} onChange={event => { setMedia(event.target.value); setFilter({ query: query.trim(), media: event.target.value }); }}>{[['all', '全部类型'], ['image', '图片'], ['video', '视频'], ['audio', '声音'], ['text', '文字'], ['other', '其他']].map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select><button type="submit">搜索</button></form>
   {error && <div className="storage-error" role="alert"><span>{error}</span><button onClick={() => setVersion(value => value + 1)}>重新读取</button></div>}
   {loading ? <div className="storage-empty" role="status"><p>正在读取已登记原件…</p></div> : rows.length ? <div className="legacy-storage-list">{rows.map(item => <article className="legacy-storage-row" key={item.id}><div><strong>{item.name}</strong><span>{item.projectName}{item.projectStatus === 'archived' ? ' · 已归档' : ''}</span></div><span>{bytes(item.size)}</span><button onClick={() => onOpenProject(item.projectId)}>打开项目<ArrowUpRight size={14}/></button></article>)}</div> : !error && <div className="storage-empty"><HardDrive size={30}/><h2>{filter.query || filter.media !== 'all' ? '没有符合条件的文件' : '还没有已登记原件'}</h2><p>已有项目的原件会在这里显示。</p><button onClick={onAssets}>查看资产</button></div>}
   {page?.nextCursor && <button className="legacy-storage-more" disabled={more || loading} onClick={() => void loadMore()}>{more ? '正在读取…' : '加载更多'}</button>}
   <p className="legacy-storage-note">按当前权限读取已登记文件，包含可见的归档项目。列表不会删除原件或自动开始制作。</p>
  </section>
 </main>;
}
