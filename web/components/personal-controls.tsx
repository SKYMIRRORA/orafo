import { useEffect, useState, useSyncExternalStore } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { BUILTIN_PLUGINS, creditSpendOrder, readAccountControls, recordRedemption, saveAccountControls, subscribeAccountControls, DEFAULT_ACCOUNT_CONTROLS, type AccountPanel } from '@/lib/orafo/account-controls';

export function PersonalControlDialog({ panel, onClose }: { panel: AccountPanel | null; onClose: () => void }) {
  const controls = useSyncExternalStore(subscribeAccountControls, readAccountControls, () => DEFAULT_ACCOUNT_CONTROLS);
  const [code, setCode] = useState('');
  const [redeemMessage, setRedeemMessage] = useState('');
  const [watermarkText, setWatermarkText] = useState(controls.watermark.text);
  useEffect(() => { if (panel === 'watermark') setWatermarkText(readAccountControls().watermark.text); }, [panel]);
  const title = panel === 'order' ? '积分消耗顺序' : panel === 'redeem' ? '权益兑换' : panel === 'watermark' ? 'AI 水印设置' : 'ORAFO Plugin';
  const save = (next: typeof controls) => saveAccountControls(next);
  return <Dialog open={panel !== null} onOpenChange={open => { if (!open) { setRedeemMessage(''); onClose(); } }}>
    <DialogContent className="personal-control-dialog">
      <DialogTitle>{title}</DialogTitle>
      <DialogDescription className="sr-only">{title}</DialogDescription>
      {panel === 'order' && <ol className="personal-control-list">{creditSpendOrder.map((item, index) => <li key={item.id}><strong>{index + 1}. {item.title}</strong><p>{item.detail}</p></li>)}</ol>}
      {panel === 'order' && <p>这个顺序由账本执行：先冻结最先到期的积分。这里不能改成先扣充值。</p>}
      {panel === 'redeem' && <>
        <p>填写兑换码后只记在这台浏览器。当前服务没有兑换目录，不会发放积分，也不会改变会员。</p>
        <label>兑换码<input aria-label="兑换码" value={code} maxLength={32} onChange={event => setCode(event.target.value)} /></label>
        <button type="button" onClick={() => { const result = recordRedemption(code); setRedeemMessage(result.message); if (result.ok) setCode(''); }}>记下兑换码</button>
        {redeemMessage && <p role="status">{redeemMessage}</p>}
        {controls.redemptionNotes.length > 0 && <ul>{controls.redemptionNotes.map(item => <li key={item.code}>{item.code}</li>)}</ul>}
        <p>服务端核销需要环境变量 ORAFO_REDEEM_CODES。配置前，这些记录不会变成积分。</p>
      </>}
      {panel === 'watermark' && <>
        <p>打开后，图片和视频预览右下角显示文字。这不改供应商文件，也不代替去水印权益。</p>
        <label><input type="checkbox" checked={controls.watermark.show} onChange={event => save({ ...readAccountControls(), watermark: { ...readAccountControls().watermark, show: event.target.checked } })} /> 在预览上显示水印</label>
        <label>水印文字<input aria-label="水印文字" value={watermarkText} maxLength={8} onChange={event => setWatermarkText(event.target.value)} onBlur={() => { save({ ...readAccountControls(), watermark: { ...readAccountControls().watermark, text: watermarkText } }); setWatermarkText(readAccountControls().watermark.text); }} /></label>
      </>}
      {panel === 'plugin' && <>
        <p>这里只记下要使用的内置连接，不会下载或安装第三方插件。模型是否可用，仍以工具页的连接状态为准。</p>
        <ul className="personal-control-list">{BUILTIN_PLUGINS.map(plugin => <li key={plugin.id}><label><input type="checkbox" checked={controls.pluginIds.includes(plugin.id)} onChange={event => { const current = readAccountControls(); const pluginIds = event.target.checked ? [...current.pluginIds, plugin.id] : current.pluginIds.filter(id => id !== plugin.id); save({ ...current, pluginIds }); }} /> <strong>{plugin.name}</strong></label><p>{plugin.note}</p></li>)}</ul>
      </>}
      <button type="button" onClick={onClose}>完成</button>
    </DialogContent>
  </Dialog>;
}
