import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
const root='C:/Users/qianye/Documents/ChatGPT/orafo';
const out=path.join(root,'rebuild/design/series-adaptation-method-20261005-v1');
const base='rebuild/.local/backend-build-narration-product-union-v2';
const rows=[
 ['MAIN-SKILL','ORAFO-完全重构开发命令.md',1877,1907,'13.3–13.4','真实版本化方法包与系列适配完整输出'],
 ['MAIN-LAYOUT','ORAFO-完全重构开发命令.md',2889,2903,'PF10','可编辑图层/字体、安全区、溢出'],
 ['MAIN-LOCALIZATION','ORAFO-完全重构开发命令.md',2971,2987,'PF15','源译对、术语、人审、多对多映射及局部失效'],
 ['MAIN-DELIVERY','ORAFO-完全重构开发命令.md',3095,3111,'PF22','版本清单、来源日期、固定包与发布状态'],
 ['DEEP-SERIES','docs/design/ORAFO-用户需求与产品版图深设计.md',167,181,'4.2','多集Series/单集工程与本方法多版派生不是同一语义'],
 ['DEEP-MATRIX','docs/design/ORAFO-用户需求与产品版图深设计.md',311,327,'J3','明确矩阵与局部阻塞、代表试样后扩批'],
 ['DEEP-AUDIOVISUAL','docs/design/ORAFO-用户需求与产品版图深设计.md',390,403,'6 音画本地化','字幕翻译不等于完整音画本地化'],
 ['DEEP-INPUT','docs/design/ORAFO-画布与制作工具深设计.md',100,125,'2.4–2.5','固定输入及批处理对象语义'],
 ['DEEP-TRANSFORM','docs/design/ORAFO-画布与制作工具深设计.md',152,173,'3.3','原坐标/裁切/PTS/时间基准/音频sample变换账本'],
 ['DEEP-BATCH','docs/design/ORAFO-画布与制作工具深设计.md',413,433,'10.1–10.3','矩阵、明确局部采用、局部重算'],
 ['DEEP-AB','docs/design/ORAFO-画布与制作工具深设计.md',624,634,'13.11','A/B非恒定时间映射及画面内文字全区间检查'],
 ['DEEP-METHOD','docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md',224,283,'4.1–4.6','方法包、固定依赖与真实质量检查'],
 ['DEEP-RECOVERY','docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md',598,608,'6.6','已受理/未知恢复的不同边界'],
 ['DEEP-STAGES','docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md',900,932,'12.8','步骤用既有运行事实，不另建状态机/调度器'],
 ['CODE-RECIPE',base+'/internal/domain/project_recipe.go',16,198,'ProductCardRecipe / CompileProjectRecipe','只有固定商品卡几何、标题图层等受限配方'],
 ['CODE-VISUAL',base+'/internal/domain/clip_visual.go',11,186,'ClipVisual / ResolveClipVisualGeometry','静态非破坏裁切/缩放/偏移、有理数几何'],
 ['CODE-CANVAS',base+'/internal/artboard/renderer.go',25,220,'Renderer.Render','原图实际bytes/字体固定profile、actual PNG及网络阻断'],
 ['CODE-CANVAS-CHECK',base+'/renderer/request.mjs',1,58,'request validation','实际保护图层边界/完整alpha约束'],
 ['CODE-DESIGN',base+'/internal/domain/product_visual_design.go',10,138,'ProductVisualDesignPropertiesV1','image/text/rect可编辑结构和明确能力范围'],
 ['CODE-DELIVERY',base+'/internal/data/delivery.go',174,228,'deliveryRender / DeliverySRT / deliveryPreflight','固定render与实际清单入口'],
 ['CODE-SEAL',base+'/internal/data/delivery.go',555,901,'DeliveryPreparation / freezeDelivery / sealDelivery','准备bytes、固定清单、seal及历史版本'],
 ['CODE-ADAPTER',base+'/internal/harness/production_domain_bridge.go',40,95,'productionDomainAdapter / productionDomain','同一Production workflow的真实profile注册'],
 ['CODE-UNION',base+'/internal/domain/method_domain_execution.go',7,97,'MethodDomainExecutionV1','strict单一实际领域联合，nil旧hash保持'],
 ['CODE-NARRATION',base+'/internal/harness/narration_method_activities.go',11,120,'narrationProductionAdapter','旁白已存在真实Production执行/收尾路径'],
 ['CODE-NARRATION-SOURCE',base+'/internal/harness/narration_method_asr_test.go',91,221,'actual PG ASR source tests','固定区间/换head/权限/未知/旧guard专项作为可复用证据']
];
const inventory=rows.map(([id,relative,start,end,section,claim])=>{
 const filename=path.join(root,relative);const bytes=fs.readFileSync(filename);const lines=bytes.toString('utf8').split(/\r?\n/);
 if(start<1||start>lines.length)throw Error('invalid line '+id);
 return {id,path:filename.replaceAll('\\','/'),sha256:crypto.createHash('sha256').update(bytes).digest('hex'),lines:{start,end:Math.min(end,lines.length)},section,claim,excerpt:lines.slice(start-1,Math.min(end,lines.length)).join('\n')};
});
const doc={schemaVersion:1,kind:'series-adaptation-readonly-citations',productBaseline:{path:base,files:1283,manifestSHA256:'c3f900ece63bad8d6868bed2f923b5f86c18a44298aabb94dc1b85f31bbc7785'},limitations:['Only read-only source/spec audit. No new product implementation.','Existing capability tests are evidence of reusable primitives, not acceptance of a new series method.','Later Reference065/066 and Research068 integration remains Root-owned.'],citations:inventory};
fs.writeFileSync(path.join(out,'citations.json'),JSON.stringify(doc,null,2)+'\n');
console.log(JSON.stringify({citations:inventory.length,sha256:crypto.createHash('sha256').update(fs.readFileSync(path.join(out,'citations.json'))).digest('hex')}));
