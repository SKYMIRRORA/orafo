import { useEffect, useState, useSyncExternalStore } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { BUILTIN_PLUGINS, creditSpendOrder, persistAccountControls, readAccountControls, redeemAccountCode, subscribeAccountControls, DEFAULT_ACCOUNT_CONTROLS, type AccountPanel } from '@/lib/orafo/account-controls';

export function PersonalControlDialog({ panel, onClose, redemptionConfigured }: { panel: AccountPanel | null; onClose: () => void; redemptionConfigured?: boolean }) {
  const controls = useSyncExternalStore(subscribeAccountControls, readAccountControls, () => DEFAULT_ACCOUNT_CONTROLS);
  const [code, setCode] = useState('');
  const [redeemMessage, setRedeemMessage] = useState('');
  const [watermarkText, setWatermarkText] = useState(controls.watermark.text);
  useEffect(() => { if (panel === 'watermark') setWatermarkText(readAccountControls().watermark.text); }, [panel]);
  const title = panel === 'order' ? '积分消耗顺序' : panel === 'redeem' ? '权益兑换' : panel === 'watermark' ? 'AI 水印设置' : 'ORAFO Plugin';
  const save = (next: typeof controls) => { void persistAccountControls(next); };
  return <Dialog open={panel !== null} onOpenChange={open => { if (!open) { setRedeemMessage(''); onClose(); } }}>
    <DialogContent className="personal-control-dialog">
      <DialogTitle>{title}</DialogTitle>
      <DialogDescription className="sr-only">{title}</DialogDescription>
      {panel === 'order' && <ol className="personal-control-list">{creditSpendOrder.map((item, index) => <li key={item.id}><strong>{index + 1}. {item.title}</strong><p>{item.detail}</p></li>)}</ol>}
      {panel === 'order' && <p>这个顺序由账本执行：先冻结最先到期的积分。这里不能改成先扣充值。</p>}
      {panel === 'redeem' && <>
        <p>工作室所有者提交兑换码。服务端对照已配置的兑换目录入账充值积分。同一工作室同一码只入账一次。编辑不能兑换。</p>
        {redemptionConfigured === false && <p role="status">管理员尚未配置兑换目录，现在提交不会发放积分。</p>}
        <label>兑换码<input aria-label="兑换码" value={code} maxLength={32} onChange={event => setCode(event.target.value)} /></label>
        <button type="button" disabled={redemptionConfigured === false} onClick={() => { void redeemAccountCode(code).then(result => { setRedeemMessage(result.alreadyRedeemed ? `这个兑换码已经入账 ${result.credits} 点，没有再次发放。` : `已入账 ${result.credits} 点，到期时间以账户为准。`); setCode(''); }).catch(reason => setRedeemMessage(reason instanceof Error ? reason.message : '兑换没有完成')); }}>兑换</button>
        {redeemMessage && <p role="status">{redeemMessage}</p>}
        <p>目录由服务环境变量 ORAFO_REDEEM_CODES 配置。未配置或无效的码不会发放积分。</p>
      </>}
      {panel === 'watermark' && <>
        <p>打开后，图片和视频预览右下角显示文字。这不改供应商文件，也不代替去水印权益。</p>
        <label><input type="checkbox" checked={controls.watermark.show} onChange={event => save({ ...readAccountControls(), watermark: { ...readAccountControls().watermark, show: event.target.checked } })} /> 在预览上显示水印</label>
        <label>水印文字<input aria-label="水印文字" value={watermarkText} maxLength={8} onChange={event => setWatermarkText(event.target.value)} onBlur={() => { save({ ...readAccountControls(), watermark: { ...readAccountControls().watermark, text: watermarkText } }); setWatermarkText(readAccountControls().watermark.text); }} /></label>
      </>}
      {panel === 'plugin' && <>
        <p>这里只记下要使用的内置连接，不会下载或安装第三方插件。模型是否可用，仍以工具页的连接状态为准。</p>
        <ul className="personal-control-list">{BUILTIN_PLUGINS.map(plugin => <li key={plugin.id}><label><input type="checkbox" checked={controls.pluginIds.length === 0 || controls.pluginIds.includes(plugin.id)} onChange={event => { const current = readAccountControls(); const all = BUILTIN_PLUGINS.map(item => item.id); const base = current.pluginIds.length === 0 ? all : current.pluginIds; const next = event.target.checked ? [...new Set([...base, plugin.id])] : base.filter(id => id !== plugin.id); save({ ...current, pluginIds: next.length === all.length ? [] : next }); }} /> <strong>{plugin.name}</strong></label><p>{plugin.note}</p></li>)}</ul>
      </>}
      <button type="button" onClick={onClose}>完成</button>
    </DialogContent>
  </Dialog>;
}
