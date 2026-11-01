"use client";

import { deskSections, useModelCatalog, useModelDesk } from '@/lib/orafo/model-catalog';
import type { Capability, Usage } from '@/lib/orafo/runtime';
import { capabilityConfigCheckHint, type CapabilityConfigFamily } from '@/lib/brand';

const ROWS: { label: string; id: string; env: CapabilityConfigFamily; hint?: string; sub?: { label: string; id: string; env: CapabilityConfigFamily } }[] = [
 { label: '文本', id: 'text.generate', env: 'text' },
 // 参考图出图走已配置的 Seedream 编辑通道，所以未配置时提示图像编辑相关配置。
 { label: '图片', id: 'image.generate', env: 'image', sub: { label: '参考图出图', id: 'image.multireference', env: 'image_edit' } },
 { label: '图像编辑', id: 'image.edit', env: 'image_edit' },
 { label: '视频', id: 'video.generate', env: 'video' },
 { label: '配音', id: 'audio.tts', env: 'tts' },
 { label: '识别', id: 'audio.asr', env: 'asr' },
 { label: '语音输入', id: 'audio.dictate', env: 'tts', hint: '语音输入走千问识别，默认共用语音合成相关配置，也可单独填写语音输入相关配置。修改后重新运行 npm run dev' },
];

function capabilityById(capabilities: Capability[], id: string) {
 return capabilities.find(item => item.id === id);
}

function statusText(capability: Capability | undefined) {
 if (!capability?.available) return '未就绪';
 const model = capability.model?.trim();
 return model ? `已配置 · ${model}` : '已配置';
}

function configureHint(env: CapabilityConfigFamily) {
 return capabilityConfigCheckHint(env);
}

function speechMinutes(seconds: number) {
 const minutes = seconds / 60;
 const whole = Math.round(minutes);
 if (Math.abs(minutes - whole) < 1e-9) return String(whole);
 return (Math.round(minutes * 10) / 10).toFixed(1);
}

function hasMeasurement(usage: Usage, key: keyof Usage['used'], policy: string, unit: string, certainty: string) {
 const measurement = usage.measurements?.[key];
 return measurement?.countingPolicy === policy && measurement.unit === unit && measurement.certainty === certainty
  && Number.isFinite(usage.used[key]) && usage.used[key] >= 0;
}

function measuredSeconds(usage: Usage, key: 'videoSeconds' | 'speechSeconds') {
 if (usage.measurements?.[key]?.countingPolicy === 'not_collected') return '供应商尚未回报';
 if (!hasMeasurement(usage, key, 'provider_reported_only', 'second', 'reported')) return '统计口径未提供';
 return key === 'speechSeconds' ? `${speechMinutes(usage.used[key])} 分钟（仅已报告）` : `${usage.used[key]} 秒（仅已报告）`;
}

function StatusLine({ label, capability, env, hint, sub }: { label: string; capability: Capability | undefined; env: CapabilityConfigFamily; hint?: string; sub?: boolean }) {
 const missing = !capability?.available;
 return <>
  <div className={sub ? 'model-status-sub' : 'model-status-row'}>
   <span>{label}</span>
   <span className={missing ? 'is-missing' : 'is-ready'}>{statusText(capability)}</span>
  </div>
  {missing ? <p className={sub ? 'model-status-hint is-sub' : 'model-status-hint'}>{hint ?? configureHint(env)}</p> : null}
 </>;
}

export function ModelStatus({ capabilities, usage }: { capabilities: Capability[]; usage: Usage }) {
 const models = useModelCatalog();
 const desk = useModelDesk();
 const sections = desk ? deskSections(desk) : [];
 const used = usage.used;
 const imageCallsRecorded = hasMeasurement(usage, 'images', 'pre_dispatch_reservation', 'image', 'reserved');
 const cap = imageCallsRecorded
  ? usage.caps.images === null ? `图片额度记录：${used.images} 张（服务端未设限制）` : `开发期图片额度记录：${used.images} / ${usage.caps.images} 张`
  : usage.caps.images === null ? '图片用量：统计口径未提供' : `图片用量：统计口径未提供，开发期上限 ${usage.caps.images} 张`;
 const text = hasMeasurement(usage, 'textTokens', 'provider_reported_only', 'token', 'reported')
  ? `${used.textTokens} tokens（仅供应商已报告）` : usage.measurements?.textTokens?.countingPolicy === 'not_collected' ? '供应商尚未回报' : '统计口径未提供';
 const total = `视频：${measuredSeconds(usage, 'videoSeconds')} · 配音：${measuredSeconds(usage, 'speechSeconds')} · 文本：${text}`;
 return <section className="model-status">
  <h2 className="model-status-title">模型能力</h2>
  <ul className="model-status-list">
   {ROWS.map(row => <li key={row.id}>
    <StatusLine label={row.label} capability={capabilityById(capabilities, row.id)} env={row.env} hint={row.hint} />
    {row.sub ? <StatusLine label={row.sub.label} capability={capabilityById(capabilities, row.sub.id)} env={row.sub.env} sub /> : null}
   </li>)}
  </ul>
  <p className="model-status-usage">{cap}</p>
  {imageCallsRecorded ? <details><summary>调用记录口径</summary><p className="model-status-hint">额度在联系模型前计入，可能包含未实际发出的项目，不代表实际计费或成功出图；失败和未知项目也可能计入，未记录的历史调用需另计。</p></details> : null}
  {usage.caps.images === null ? <details><summary>额度说明</summary><p className="model-status-hint">仍按已授权的开发额度执行。</p></details> : null}
  <p className="model-status-usage">{total}</p>
  {(usage.measurements?.videoSeconds?.countingPolicy === 'not_collected' || usage.measurements?.speechSeconds?.countingPolicy === 'not_collected' || usage.measurements?.textTokens?.countingPolicy === 'not_collected') && <p className="model-status-hint">供应商没有回报这一项时，不把缺少的数字写成 0。接入供应商用量后，这里才显示已报告的数量。</p>}
  <details><summary>账本范围说明</summary><p className="model-status-hint" role="note">本页为模型调用用量与能力状态，不是账户余额或订单流水；充值与订单请到账单中心核对。两者尚未合并为统一账本。</p></details>
  <details><summary>用量口径说明</summary><p className="model-status-hint">供应商用量与本地积分账本分开。未采集表示本服务未保留该类供应商用量；统计口径未提供表示当前回执没有可核验的计数说明。两者均不代表零消耗，也不据此估算 tokens 或实付金额；实际积分须查原任务的冻结、结算及释放记录。</p></details>
  {desk ? <>
   <h2 className="model-status-title">模型</h2>
   {sections.map(section => <div key={section.id}>
    <h3 className="model-status-title">{section.name}</h3>
    <ul className="model-status-list">
     {section.models.map(model => <li key={model.id}>
      <div className="model-status-row"><span>{model.name}</span><span className={model.ready ? 'is-ready' : 'is-missing'}>{model.status === 0 ? '已停用' : model.ready ? '已接入' : '已记录'}</span></div>
      {model.ready && model.boundChannels[0] ? <p className="model-status-hint">{model.boundChannels[0].name} · {model.boundChannels[0].type}{model.upstream ? ` · ${model.upstream}` : ''}</p> : null}
     </li>)}
    </ul>
   </div>)}
   {desk.missing.length > 0 && <>
    <h3 className="model-status-title">通道上还没有资料</h3>
    <ul className="model-status-list">{desk.missing.map(name => <li className="model-status-row" key={name}><span>{name}</span><span className="is-missing">未登记</span></li>)}</ul>
   </>}
   <details><summary>状态含义</summary><p className="model-status-hint">已记录只表示菜单里有这个名字。已接入表示当前通道对上了上游模型。密钥和地址不在这里。</p></details>
  </> : models.length > 0 && <>
   <h2 className="model-status-title">已记录的模型</h2>
   <ul className="model-status-list">
    {models.map(model => <li className="model-status-row" key={model.id}><span>{model.name}</span><span className={model.ready ? 'is-ready' : 'is-missing'}>{model.ready ? '已接入' : '已记录'}</span></li>)}
   </ul>
   <details><summary>目录说明</summary><p className="model-status-hint">目录记于 2026-10-18。已记录只表示菜单里有这个名字，生成仍走已经接上的通道。</p></details>
  </>}
 </section>;
}
