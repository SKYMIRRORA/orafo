# PF18.2 / PX18 素材证据检索：缺口与第一段服务端合同

2026-09-21。§1保留实施前的缺口核对，§2–4及末尾裁决是本次实现合同。当前后端已进入360文件冻结候选，77项相关测试通过，前端正在真实原件贯通验收，尚未发布搜索。没有新增迁移、持久索引或模型调用。完整PF18.2/PX18保留，不以本段代替自然语言/OCR/画面检索或跨项目替换。

## 1. 现有能力与明确缺口

| 检查位置 | 实际已有 | 缺口 |
| --- | --- | --- |
| `studio/src/AssetsStudio.tsx:317` | 当前项目snapshot的原文件名、显示名、标签、用途做大小写忽略includes；媒体类型过滤 | 无服务端证据查询、正文/转录匹配、分页、命中高亮与直接定位 |
| `AssetsStudio.tsx:600` | text/*且<=256KiB时，按需读取原件前12000字符显示 | 文本预览不在搜索中；大小/截取边界不能伪称已全文检索 |
| `studio/src/App.tsx:488` | 顶部CtrlK搜索项目 | 不是统一素材内容搜索 |
| `backend/migrations/036_asset_organization.sql` | 项目共享AssetMetadata，字段修订与写入来源；标签/用途 | 没有文本段落、OCR区域、画面区间或向量索引 |
| `backend/migrations/018_transcripts.sql`、`domain/transcript.go` | branch级已保存Transcript、固定AssetID/SHA、segmentID、源毫秒区间、修订及校正历史 | 当前UI只在一个对象内过滤；没有跨素材命中检索或通用证据定位API |
| `data/transcript.go:223`、`transcript_caption_guard.go` | 源区间与Clip使用位置有有理数映射；字幕锚失效守卫 | 不能把源时间直接当时间线时间；手写字幕没有原件来源，不能强挂到Asset |
| `data/store.go:205` | CheckProject + RepeatableRead读取；素材项目共享、transcript按branch读 | 新检索必须重用权限与branch校验，不能用workspace范围的裸Asset读取扩大正文范围 |
| 全`backend/internal`、`migrations`、`studio/src` no-ignore检索 | 未找到AssetSearch专属实现、tsvector、pgvector/embedding、OCR文本/区域或视觉片段索引 | 自然语言语义、OCR/画面证据、中文可测分词、索引构建/失效/重建仍是待交付范围 |

主规格§27.18要求关键词/自然语言+过滤、文本/字幕/OCR/画面依据和段落/区域/时间码定位，并要求embedding不可用时关键词仍可用。PX18还要求100混合原件搜索“红色包装出现的镜头”看见实际依据及时间码，以及跨两项目的替换影响；本段不能用文件名或标签“红色包装”冒充画面识别。

## 2. 建议先交付的独立一段

**在素材库增加只读“证据检索”，检索当前项目原件资料、可解码UTF-8文字原件，以及当前方案已保存的最新转录；展示逐条依据，定位原段落或原件源时间。**

查询和定位不启动转录、OCR、embedding、模型Run、媒体生成或领域命令。不自动提交用户未确认的推断。已保存转录作为“转录文字”证据而非画面事实；文本改过但时间未重新确认的句段明确标“时间待复核”。

第一段采取 **无持久新索引的有界只读查询**：资料和最新转录来自现有PG行，UTF-8原件通过受控Asset存储读取。本次不新增检索缓存，禁止在GET里写Asset/metadata、建立任务或持久化索引。这样无需先占迁移；不是宣称已实现规格的全文/向量索引。后续可将同一证据schema换成持久投影，必须另审构建/失效/原子代次/权限及失败状态。

这条链可独立交付，且原件无损、搜索即用、embedding不存在也能查真实关键词。大规模和OCR/画面/语义属于后续明确增量，未覆盖范围必须随每次结果展示。

## 3. 只读API草案（版本1）

### 3.1 查询

`GET /api/v1/projects/{projectId}/asset-search?branchId=...&q=...&media=all&source=all&limit=20&cursor=...`

- `branchId`必填且必须属于该项目。每次请求先检查当前session/workspace/project访问权；沿用CheckProject，viewer和归档项目允许合法读取，撤销成员权限后不能从缓存取回内容。
- 资料/文字原件属于项目；转录只取请求branch内的最新已保存document，不搜索其他branch、未落盘草稿或历史revision。不是跨项目正文索引。
- `q`为trim后1–120 Unicode codepoints的普通字面关键词；不支持正则/SQL/布尔语法。第一段按逐rune Unicode小写映射作连续字面匹配，原文不做NFKC/空白重写；中文连续片段可测，混合英文忽略大小写。没有语义理解，不把自然句改写成推断。
- `media=all|image|video|audio|text|other`；`source=all|metadata|text|transcript`。`limit`1–50，默认20个来源容器(field/段落/segment)，不是20份原件，也不是关键词出现次数。非法过滤值400，不静默放宽。
- 必须按AssetID分组呈现；名称相同不合并。命中稳定顺序拟为：来源优先metadata/text/transcript → assetId → sourceId → segment/paragraph位置。第一段不伪装“AI相关度”或显示相似度百分比。
- 响应`schemaVersion, projectId, branchId, projectRevision, query, matcherVersion, items, nextCursor, counts, coverage, limits`。`query`回显规范化q与过滤；items每条是一个有身份的来源容器(field/段落/segment)。`counts`明确`matchedAssets`与`matchedEvidence`，在coverage不完整时标`complete:false`，不能只写“无结果”。
- cursor绑定workspace/project/branch、query+filter+matcher摘要、projectRevision、branchRevision、完整来源扫描digest和结果偏移；服务端验证所有scope并重做权限检查。任一project revision变化返回`search_cursor_stale`409并保留旧列表，UI明确重新搜索；不能混两次修订，也不能从cursor获得额外权限。opaque采用规范JSON编码，拒绝未知字段、重复字段及非规范Unicode编码；不能信客户端给的计数/权限/证据文本。

### 3.2 命中结构与Unicode位置

```ts
type AssetSearchHit = {
  evidenceKey: string; // 可解析的版本化来源身份；不是可任意fetch的URL
  asset: {id:string; name:string; displayName:string; mimeType:string; sha256:string};
  source: {
    kind:'metadata'|'text'|'transcript';
    sourceId:string; revision:number|null; branchId:string|null;
    field?:'name'|'displayName'|'tag'|'purpose'; fieldOrdinal?:number;
    paragraph?:number; segmentId?:string;
    extractorVersion?:'utf8-original-newlines-v1'; textSHA256:string;
    alignment?:'provider'|'text_changed'|'human_checked';
  };
  excerpt:{text:string; startCp:number; endCp:number; clippedBefore:boolean; clippedAfter:boolean};
  matches:{startCp:number;endCp:number}[]; // 半开区间；同一source文字坐标
  locator:
    | {kind:'metadata';field:string;fieldOrdinal?:number}
    | {kind:'paragraph';paragraph:number;startCp:number;endCp:number}
    | {kind:'sourceTime';startTick:number;endTick:number;timebase:1000};
};
```

- 所有`Cp`为Unicode codepoints/runes，**不是UTF-8 bytes，也不是JS UTF-16下标**。UI用`Array.from(text)`切片；组合字符、emoji、CRLF、中文前缀必须实测。
- UTF-8严格解码，允许移除文件起始BOM；其余换行和正文保持。段落按空白行分隔，保留其在BOM移除后的原始解码文本中的绝对cp范围；段号从1起。`textSHA256`对这一确切UTF-8显示文本计算，原AssetSHA仍指原字节。抽取规则改变必须提升extractorVersion。
- metadata每个field/tag单独有坐标，不能拼接后假装来自原件段落；`revision`为AssetMetadata修订（name原件字段为不可变来源）。transcript的坐标只属于固定segment.text，不把多个句段拼接成不存在的一句。
- excerpt默认以首个命中为中心，最多600cp，matches只返回excerpt内合法范围；超过范围有clipped标记，不能把被截去的文字标成未命中。每个容器在excerpt内最多返回20处matches，其余以hit.omittedMatches明确未展示数；matchedEvidence只计来源容器，不计词语出现次数。

### 3.3 定位与新鲜度

`GET /api/v1/projects/{projectId}/asset-search/evidence/{evidenceKey}?branchId=...`

- 从key提取kind/sourceId/版本与定位身份后，服务端重新验当前权限、project/branch、当前metadata/transcript修订、AssetID与SHA、源文字摘要。不信任客户端quote/range/url。
- 文字返回段落或命中周边最长2000cp窗口及其绝对起点、完整段落区间、原件受控URL。长段明确“显示命中附近文字”，仍可用既有原件查看/下载；不声称已展现全文。
- 转录返回固定segment最新核验文字、修订、alignment、源AssetID/SHA、source.start/end及毫秒timebase。区间必须在原件duration内；播放器加载metadata后seek到startTick/1000，初始暂停，用户明确“从此处播放”。播放到end后暂停；seek/解码失败保留文字依据与可重试读取。
- 原件源时间与时间线位置严格分开。此段不返回伪时间线定位，不以current adopted take替换原转录asset；如固定Take已不再当前使用，仍可在权限内查看原件并说明来源。`text_changed`可定位已有源区间但标“时间待复核”，不暗示已校准。
- 来源revision/文字摘要已变：409 `search_evidence_stale`，保留这条旧摘录并标过期，用户重新搜索；不能把旧highlight贴到新正文。来源无权/不存在按既有404或403策略处理，UI不得继续显示撤权后旧缓存。服务端不修复、不重做转录。

## 4. coverage / 上限 / 原件失败

Root冻结第一段能力上限由响应`limits`给出，不在UI硬编码假计数：资产最多2000份、转录句段最多10000；query≤120cp；page≤50命中；每UTF-8原件≤1MiB；一次查询受控读取累计≤16MiB且≤200份文本；整次扫描总字符/耗时预算为200万cp、10秒。字符预算包括原件空白和段落分隔符，剩余不足整份文字原件时该原件记budgetSkipped。达到读取/字符上限返回明确partial；查询或末尾权限重核因deadline无法完成则返回503，不发布未经最终权限核对的旧内容。同步OS文件读取不能强行抢占卡住的磁盘syscall，因此10秒是传播到DB/网络/锁/扫描的取消预算，不是操作系统级硬实时保证。这些数值进入测试证据与能力响应；调整必须同步合同。

`coverage`分开记录`metadata:{eligible,searched}`、`text:{eligible,searched,tooLarge,readFailed,invalidEncoding,budgetSkipped}`、`transcript:{documents,segmentsSearched,budgetSkipped}`、`invalidSource`及`complete`。缺失字幕、未做OCR/画面不是“索引失败”，用`unsupportedSources:['caption','ocr','visual','semantic']`与人话范围说明。用户可按当前来源过滤缩小查询；不在搜索按钮背后生成任何未授权分析。

原件读取采用受控存储接口与已授权AssetID，不接受任意本机路径或网络URL；SHA/长度可从不可变登记核对，若有异常，记录readFailed并不建立证据。严格UTF-8失败归invalidEncoding，不用replacement字符造内容。HTML/XML按纯文字转义显示，不插入DOM、不执行脚本。当前资料与已保存转录可继续返回，但失败必须使coverage非完整。

本段不新增检索缓存。原件通过既有Resolve读取，允许其现有存储缓存物化与校验；这不是领域变更，也不产生分析/模型任务。**本段没有持久索引写入/重建按钮**。后续持久索引建设若需后台任务，应独立显式操作/能力、保存代次与失败状态、幂等重试，不借本接口静默写入。

## 5. 必须验收（第一段不减少完整规格）

1. 新100混合导入后在67UTF-8文字、已有带固定源区间转录、资料字段分别命中；同名不同AssetID独立。检查返回依据真实来自对应源，不是文件名冒充正文。
2. 中文字面、英文大小写、emoji/扩展平面字符/组合字符/CRLF/BOM；前后cp半开区间与UI高亮逐字相等，`<script>`纯文字无执行。
3. 项目隔离；项目共享文字与branch转录边界；外项目asset/key、同项目别branch transcript、停用成员全部拒绝。owner/viewer/归档读取正确，0领域命令/Run/转录派发。
4. 原件播放真实seek到源毫秒区间，不能跳到时间线入点；已有倍速/非零sourceIn Clip不影响源定位。测试200ms容差与实际播放帧、暂停/关闭销毁，不只检查button存在。
5. 转录改文字/改时间、metadata修订、查询翻页期间项目revision变化；旧证据定位409、旧cursor409，保留旧输入并准确标过期，不自动贴新文字。
6. 单原件超限、累计预算、无效UTF-8、读取失败、服务503、离线、原件404；部分coverage与真正0命中分开。原件读取恢复重试仍是GET，无付费或领域副作用。
7. 字段过滤AND、媒体/source组合、稳定分页无重复/遗漏、计数区分原件/命中。后端不能读完整项目snapshot然后向浏览器传所有文本冒充分页。
8. desktop/390结果→证据→返回，44px/焦点/长段滚动，底部不遮结果，键盘清除/搜索/翻页可达；view-only控件不降低整页可读性。
9. 原件/资料/Take/Clip/BoardItem/Entity前后保持，查询与定位零POST。专属合成转录fixture证明现有数据的读取链，不冒充真实供应商识别质量；真实OCR/视觉/NL仍未验。

## 6. 后续完整范围

下一段须新增真实字幕来源区分与字幕/时间线定位；持久全文投影/可测中文策略；视觉帧/OCR区域的真实抽取、sourceSHA/分析代次/区间/区域及可信来源；语义检索与关键词降级；最后以实际红色包装视频而非标签替代完成PX18。跨项目替换影响属于PF18.4/PX18另一条链，不能由本项目搜索结果推断“仅这些使用”。

本页§2–4已由Root确认并冻结为实施版。Root可负责后端；Entity负责已审图后的独立UI。现有AssetsStudio热修保持冻结，任何接线另列新delta；不碰Workbench/现有转录编辑流程。

## Root冻结裁决（2026-09-21收到）

- items每条一个field/段落/segment来源容器；matchedEvidence计容器，matches只含excerpt内最多20处；omittedMatches明确其余数量。
- cursor再绑定branchRevision和实际result-set digest；原件读取失败/预算导致候选集合变化必须409，不能混页。
- coverage增加资产2000/转录句段10000上限及invalidSource；保留1MiB/文件、16MiB/200文本、200万cp/10秒上限。
- Evidence GET重新从当前源构建并验证，不信任key里的quote/range。
- 原件Resolve可使用既有存储缓存物化/校验；不创建领域、分析、模型任务；本段不新加检索缓存，不占迁移。
- Root独占domain/data/assetsearch/httpapi及接线；Entity不碰这些文件，UI待生成图根审。

## Root补充冻结（计数/流式/来源）

metadata eligible/searched以资产计，text以text/*原件计，transcript以句段计，TranscriptDocuments另顶层字段；正式字段名以Root新增domain DTO为准，不按本草案camelCase强改服务端。tag fieldOrdinal零基，首项必须显式0。查询增量计算digest/count只保留当前页，不能把全部命中保存在内存；未完整扫描容器不发布精确omitted数。原文窗口cp为绝对位置，UI切片先减window.startCp再按Array.from转换。每份transcript表当前document与revision都参与检索，不读history/original_document。

Prompt独立只读审查确认现有validateTranscript主要验segment结构，不足以替代新证据来源校验。新检索显式验实际Asset SHA/duration、timebase=1000、源范围与segment子范围、Take→Asset/Entity/Project/Branch引用；拒绝invalidSource。Take或Entity因采用/资料变更导致的revision增加不自动否定同一不可变原件，不能要求source旧revision等于当前。该裁决Root已接受。
