import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
const root = path.dirname(new URL(import.meta.url).pathname).replace(/^\/(?=[A-Za-z]:)/, '');
const digest = p => crypto.createHash('sha256').update(fs.readFileSync(p)).digest('hex');
const write = (p, data) => fs.writeFileSync(path.join(root, p), JSON.stringify(data, null, 2) + '\n', {flag:'wx'});
const generated = 'C:/Users/qianye/.codex/generated_images/01a10839-5b54-7110-8211-5ee06f94a277/exec-f3ffd81c-e6ff-4855-810e-a17ec9089ad5.png';
fs.mkdirSync(path.join(root, 'mock-states-v2'), {recursive:true});
fs.copyFileSync(generated, path.join(root, 'mock-states-v2/original.png'), fs.constants.COPYFILE_EXCL);
const reviews = [
  ['mobile-v1', 'revise', [
    '虚构 20 / 500 字数限制、资源时间与三点菜单。',
    '还有两项被误注为第 3–6 步，实际只有四个资源，最近两步保持原文。',
    '未标明原 Run 运行中和右侧为另一个任务示例。'
  ], ['单列结构、默认关闭选项与保留原文说明清楚。']],
  ['mobile-v2', 'ready-for-root-review', [], [
    '已移除虚构字数限制、时间、三点菜单和错误步骤范围。',
    '原任务运行中与压缩记录固定分开，右侧明确为另任务示例。',
    '当前创建预算最多 4 步与右侧第 7 步示例区分。',
    '原文保留、估算不是账单、只读结果动作清楚；底部按钮未覆盖说明。',
    '剩余数量提示为向下查看，没有额外生成动作；实际浏览器尺寸仍须验收。'
  ]],
  ['states-v1', 'revise', ['四个只读查询按钮被生成成琥珀实心，须改为既有薄荷描边以区分告警色和操作色。'], ['六态标题与动作符合合同；未知结果无再生成，遗忘/撤权无旧正文。']],
  ['states-v2', 'ready-for-root-review', [], [
    '四个查询按钮已改为薄荷描边，告警与动作颜色区分。',
    '无法缩减、材料变化、结果待核对、遗忘、读取失败、撤权六态均有明确文字。',
    '没有自动重生成或重新压缩控件；仅查询语义清楚。',
    '遗忘按钮禁用、身份最小保留；撤权不显示源内容。',
    '保持六个互斥状态的设计板，不把多错误拼成实际任务状态。'
  ]]
];
for (const [name,status,findings,passed] of reviews) {
  const asset = `mock-${name}/original.png`;
  write(`self-review-${name}.json`, {version:1,asset,sha256:digest(path.join(root,asset)),status,reviewer:'context_ui_finish',findings,passed,rootApproval:false,productionImplemented:false,browserVerified:false});
}
const provenance = [
  {asset:'mock-mobile-v2/original.png',prompt:'prompt-mobile-v2.txt',source:'mock-mobile-v1/original.png',generatedPath:'C:/Users/qianye/.codex/generated_images/01a10839-5b54-7110-8211-5ee06f94a277/exec-e568bd46-6220-4724-a971-d3d02baeaa7e.png'},
  {asset:'mock-states-v1/original.png',prompt:'prompt-states-v1.txt',generatedPath:'C:/Users/qianye/.codex/generated_images/01a10839-5b54-7110-8211-5ee06f94a277/exec-96add2fc-b75f-43b2-992d-c8cc5db33aad.png'},
  {asset:'mock-states-v2/original.png',prompt:'prompt-states-v2.txt',source:'mock-states-v1/original.png',generatedPath:generated}
].map(v=>({...v,assetSha256:digest(path.join(root,v.asset)),promptSha256:digest(path.join(root,v.prompt)),mode:'built-in-imagegen'}));
write('completion-handoff-v1.json',{schemaVersion:1,kind:'context-compaction-ui-design-completion',status:'awaiting-root-mobile-and-states-image-review',assets:provenance,finalSelections:['mock-desktop-v2/original.png','mock-mobile-v2/original.png','mock-states-v2/original.png'],contract:{path:'contract-v1.md',sha256:digest(path.join(root,'contract-v1.md'))},implementationNotes:{path:'implementation-notes-ui-v1.md',sha256:digest(path.join(root,'implementation-notes-ui-v1.md'))},builtInImageCalls:3,productionFilesChanged:0,servicesChanged:0,browserVerified:false,rootApproval:false});
console.log(JSON.stringify({handoff:'design/context-compaction-ui-20261005-v1/completion-handoff-v1.json',sha256:digest(path.join(root,'completion-handoff-v1.json')),finalSelections:provenance.filter(v=>!v.asset.includes('states-v1')).map(v=>({path:v.asset,sha256:v.assetSha256}))},null,2));
