# R-1020-08：纯文字 EPUB 导入与来源保存围栏

2026-10-25，America/Los_Angeles。承接总交接第12组、[DOCX原交接](R-1020-08-novel-docx-import.md)和用户“全部完成、全权处理”。本轮在 `C:/Users/qianye/.codex/worktrees/unfinished-novel-epub/orafo`、`codex/novel-epub-import-20261025`，从已交付主线 `dc578852` 独立开发。旧DOCX回执不改写，原共享脏树/R12合并不接管；root负责集中合入、生成合同与中央六账，本树未修改这些生成物或中央文件。

## 现行用途与合同

入口仍为普通工程“故事 → 小说改编 → 原著与章节 → 选择原著文件”。输入为用户本次明确选择的 `.epub` 与当前账号/服务、工程、方案、script/text实体；输出为可核对的提取文本和封闭出处。预览、保存与模型分析仍为三个独立动作；提取成功不自动保存、分析、改编、生成或采用。

复用既有 `POST /projects/{projectID}/novel-source-preview?branchId&scriptId`，按扩展名进入独立 `novelimport.ParseEPUB`。原DOCX `Parse`、原十字段Origin/schema和TXT/Markdown/Fountain规范化/Pins合同保持；没有迁移、新持久API、Asset、二进制blob或另一份权威小说正文。明确保存仍沿原 `NovelSource` immutable文本分片、active manifest、原项目note命令与CAS，下游全书资料和分集继续读取同一份来源。

先查阅了[W3C EPUB 3.3 Recommendation](https://www.w3.org/TR/epub-33/)的OCF、package manifest/spine和XHTML章节。规范说明容器/包索引及spine阅读序；本实现采用更窄的安全profile，**不是通用EPUB阅读器或完整EPUB合规验证器**。正常EPUB也可能因CSS、封面图片、字体、DTD等超出此profile而明确拒绝，不能把拒绝都说成原书损坏。

## 支持范围与整本拒绝

- ZIP只在内存读取，不落磁盘、不执行HTML/脚本、不加载URL。核第一物理成员为精确 `mimetype`、Store、无额外字段/数据描述符，内容恰为 `application/epub+zip`；对文件成员实际解压、核CRC/声明大小，目录限零字节。拒越界/绝对路径、反斜杠、控制字符、重复/简单大小写别名、加密、symlink、特殊文件与不支持压缩。
- `META-INF/container.xml` 为唯一受支持META-INF文件，严格命名空间/version1.0，恰一个rootfile。OPF为EPUB3的package version3.0，限定metadata/manifest/spine，必需身份/标题/语言/修改时间可核；manifest ID、路径与spine idref真实存在且不重复。多rendition、fallback/外部资源和不支持的属性/结构整本拒绝。
- URI只解码一次；拒外部/绝对/authority/query/manifest fragment、二次转义及编码分隔符/点的歧义。相对路径只能规范化到容器内的精确成员，不做URL请求或文件系统查找。原路径与Unicode字符保留，不作NFC改写。客户端/Go按已明确的逐Unicode scalar简单小写检查别名，包含Greek最终sigma/İ的同源反例；不冒称操作系统任意Unicode归一化等价。
- 全部spine项按OPF原声明顺序提取，**包括 `linear=no`**，不按ZIP顺序、文件名或导航标题排序，也不跳过非线性项。至少一个linear项；最多128项。每项必须是UTF-8 XHTML纯正文，严格XML命名空间/结构，禁DTD、自定义实体与其他处理指令。
- 仅接受显式正文块/标题与有限文字内联；保留XML解码后的文字、空白、tab和`br`换行，块间连接两个LF，空段落保留。不是原ZIP字节或浏览器排版的逐字渲染。CSS文件/链接/内联样式、hidden、脚本/事件、媒体/SVG/MathML、表格/自动列表、未知正文结构等整本拒绝，不返回部分文本。
- 导航文件必须是唯一的非spine nav，结构可核；**导航与HTML/OPF元数据不当小说正文**。导航路径明确显示在未提取范围中；额外不在spine的正文XHTML、未列资源等不偷偷省略，而是整本拒绝。nav被列入spine的复杂情形本profile亦拒绝。
- 限额独立生效：输入8MiB、总解压32MiB、单成员16MiB、256成员；container/OPF/nav各1MiB；全XML累计600,000 token、深64；正文8MiB/1,000,000 Unicode scalar、100,000段落。任何一项超限都失败，不截断，不保证各上限能同时用满。既有本机草稿容量仍单独适用，不能据此声称无限本机持久化。

## 出处、权限与旧格式

EPUB使用独立closed12字段Origin：`schemaVersion=1`、`format=epub_spine_text`、`originalName`、`originalByteLength`、`binarySHA256`、`textSHA256`、`extractorVersion=epub-spine-text-v1`、`part`（OPF路径）、`paragraphs`、`spine`、`excludedNavigation`、`originalStored=false`。没有任意metadata、XML、URL、base64、Asset或storage key。`paragraphs`覆盖提取原文；spine逐项有原idref/path、linear、Unicode区间及首末段落序号，全部段落只覆盖一次。它们不是EPUB二进制偏移。

文件adapter核本次实际原名/字节数/二进制SHA、原scope、明确格式、提取文本SHA及全部范围，再以内部 `.txt` 名进入原parser；界面显示原EPUB名。`rawHash`仍为提取UTF-8原文指纹，原normalizedHash/BOM/CRLF/章界/Pins独立。保存、持久读取、改章界和本机未保存预览恢复都校验同一closed union；原DOCX十字段定义未改成EPUB形状。

HTTP沿旧cookie/CSRF only、private/no-store、当前会员/可编辑工程、当前方案与真实script/text实体解析前后核权，以及原cookie的fresh核对。沿原3秒取消预算/native HTTP读时限、两并发解析、同actor/workspace两秒一次节流；正常认证session续期允许，不能称全DB零写。本轮未放宽CLI bearer、未新增原件存储/下载协议；原EPUB应由用户自行保留。

当前原著持久保存还必须核对完整CacheScope服务身份及当前session/CSRF；缺失时不发source写。纯本机文本预览不要求先取得这个服务scope。此为明确的安全依赖，不声称所有旧环境无变化。

## 异步输入所有权与source保存链

独立审查发现旧成功回执的可达交叉：上传或保存等待时，名称/粘贴框仍可编辑，旧成功曾清掉后来输入。仅禁止busy输入不能解决该语义，本轮保留可编辑能力并加围栏：

- source名称/正文及源章界编辑具有单调编辑版本；A→B→A也不重新认领旧操作。文件/本机识别完成时若版本或exact preview变了，当前稿保持，明确提示重新核对/选择；取消预览只丢该preview，不清另一份手写稿。
- 明确点击保存的A可按原授权继续；B新输入本身不撤销A。`previewInputOwner`只在产生preview时绑定名称/正文独立单调代际，不能在点击Save时认领已存在的B；章界调整只传递原绑定，A→B→A也不恢复所有权。原source写确认并fresh读回完全同一A后，才推进已知CAS基线；只有原绑定代际、当前编辑版本与exact preview都仍当前时才清输入。独立B可以早于Save或在等待时输入。确认A后只退休仍属该操作的旧preview/章界，不抹B；已存source章界更新从不认领另一份粘贴输入，本机恢复preview无RAM归属证据时保守保稿。其他当前稿和原保存基线不因旧结果被整包清除。A已保存与当前另行填写分别提示，B不会冒称已保存。
- 仅source-save/原章界更新传可选 `NovelWriteGuard`，贯穿 `importNovelSource` 的parse/hash、saveBlob分片/active manifest、put及 `saveNovelRecord` 各次异步读后和每次新note/隐藏命令之前。捕获原账号、工作室、session generation/CSRF、完整realm、工程/方案/稿件和页面owner；`account()`若迟回B也拒绝，不把新session当原操作授权。原canon/episode等调用没有被改成新工作流。
- 停止准备/切账号后不继续新命令；**不把AbortSignal传给已发source HTTP写**来人为制造丢ACK。已受理写保原command ID/原note，停止不回滚；可能已有不可变分片、但未完整激活source，必须回原scope GET核，不能声称完全保存或未发生，不自动重发/清理。原unknown与模型费用不受影响。

## 实际验证与失败保全

所有原件只在本树 `.local/novel-epub/`，不提交合成EPUB二进制、日志、截图、数据库或浏览器数据。

- 先保真实旧HTTP红：同合法合成EPUB被旧preview400拒为“仅DOCX”；新独立parser接旧gate后200。Go最终 **24顶层+160子例=184 PASS，0 fail/skip，两个包terminal pass、actual exit0**，包括原DOCX、EPUB安全/限额/取消/出处、真实HTTP、PG与OpenAPI路由parity。原日志 `go-pg-sealed.jsonl` SHA256 `c88e93f87a6bba52a3c6b9c9a5354298dc0082829496f85e614b91f845e880a9`。
- 真实PG只启动获准现存容器 `orafo-unfinished-docx-validation-pg:55441`，新建自有 `orafo_epub_final`；测试凭据内部读取不打印，旧`orafo_docx_final`与其他PG未改。真cookie/CSRF、无cookie/坏bearer/真实read与write bearer拒绝、错误方案/script、他工作室、当前viewer、上传中撤权、原cookie撤销均核。两次EPUB预览前后15业务表摘要一致；session续期允许且单列。schema0、全部其他client0后已停止此容器，保留数据库/容器，不删卷。这里证明预览实际PG权限；新保存链按原note/CAS的单元和普通App HTTP夹具验证，不冒称新共享业务API已部署。
- 共用 `e2e/novel-epub-book.json` 为纯文本合成书源，Go与JS按同顺序生成完全相同UTF-8 flag stored ZIP。实际Go parser与App上传均为 **2145字节**、binarySHA256 `38e761b1812fecb860ab2449dd06d5af8dc2437289443c3102f7b5a96138e396`、textSHA256 `ef62b20e65c5cea1944a587bb64bf6e2a03cf9a93bae9f76e9c9ed79580b29e2`；全spine、非线性与Unicode范围一致，不用服务端不支持的伪造类型造绿。
- 最终input-owner冻结源 **14文件191项Web单元PASS、actual exit0**；全小说15文件中另有1项原`novel-local-contract.test.ts`因未开启`NOVEL_LOCAL_CONTRACT=1`明确skip（它会访问旧8790真实API，本轮未运行、未扩大授权）。覆盖旧TXT/DOCX/source/Pins/workflow/pageDraft/HTTP/store、下游资料/分集兼容、新closed EPUB/范围/格式/Unicode别名、准备hash/迟回account B/首写已受理后停止；日志`unit-input-owner-all-novel.log`。此前28App阶段的120项日志保留，不混成当前筛选数。整仓tsc与普通生产Vite **2742模块**实际exit0，原动态/静态导入及大包告警保留。
- 自有静态5319、Edge临时context、workers1/retries0；API目标为不可用127.0.0.1:1、无自动登录，只浏览器HTTP夹具放行预览和原note命令。原DOCX8+EPUB/source23共 **31唯一普通App PASS，54.149089秒，0skip/retry/flaky/unexpected、actual exit0**。三宽1280/390/320核明确选择、全spine含linear=no、处理范围/指纹、保存两个原note与刷新回读、正文与原件不混；同时核拒绝/坏回执、取消/切TXT/切Word、关闭、A→B→A迟回、本机预览恢复、长名无横溢、取消preview保手写稿、upload B/A→B→A、A保存ACK保B、准备停止/切B0新命令、首写受理后停/切B保ID且不续写、本机异步识别不替换B。新增两例明确保存A前已有独立B（preview保存、已存章界），核原命令成功、B同DOM/selection/刷新保持；正例核自己粘贴预览经章界调整仍可正常保存并仅清自己输入。此前20/28例阶段green保留，不能冒充新增例已被此前覆盖。
- 页面写入只允许本测试明确选择的preview以及原项目note create/update；停止准备/切B用例0新command，已受理用例只保原一笔，正常保存每次两个原note。无模型、费用、采用或任意额外POST。20/28/最终31例各次结果分别保留，不相加为新用例；最终逐例ledger、错误和报告见 `app-input-owner-final/`，31个ledger均无越界。报告SHA256 `99e0625dab46ef6e0c3e79602f1e52b6f0fb4b252ecd132ce681228bde0fd495`，5319在测试结束后已无监听。界面与证据代理目视不当用户视觉/真实小说质量认可。
- 失败证据不删：最初17/19 green另2失败分别为EPUB未接pageDraft union的真实持久化缺口、A回原已开宿主的oracle假设；该schema纯例先红后绿。希腊最终sigma/İ的JS整串lower跨语言别名反例先红后绿。取消preview清手稿、upload新B/A→B→A、source保存清B、本机异步识别替换B、准备停止/切B仍发命令与已受理停止仍续manifest均有旧包/旧源码实际红；原跨账号ACK HTTP已能拦，保作回归。旧DOCX session waiter曾命中切换前在途A，应等实际B响应；仅校正oracle，不放宽私人稿断言。source-save红初次受旧“工程新版”错误优先级挡住notice，后直接核手稿字段再保真红。
- 28例阶段后独立审查又发现“先预览A、输入独立B、再保存A”与“已存A改章界时已有B”的旧归属判断缺口；原冻结`6a75e8c8…/53fe37e1…`包真实两例RED（2/4原note命令后B输入DOM消失），原件`preexisting-owner-red/`不删；最窄单文件归属修复后两例GREEN，最终31例同包再验。不是仅通过禁用busy编辑掩盖。独立只读Go/TS末审无阻断；审查不冒称审查人另跑了实际测试。

## 交付与剩余边界

最终10生产文件与201文件生产包冻结清单为 `.local/novel-epub/production-input-owner-freeze.json`，逐文件raw与canonical-LF摘要分列。源清单SHA256 `1323776d0cacb7f49e97344a1490f9d3fd0b455145e5c0ceb2d54824eb1633b2`；包清单SHA256 `be72c0b48b137d3a9a9ea9e389c0e9878c9c1e0e5b8fc2c162d9f668c8f70ecf`；末次复核source/bundle均0漂移。初次8源/20App与10源/28App阶段另有原freeze和旧包，不覆盖成最终结果；Go四生产文件从184例通过后没有变化，输入归属只解冻UI同一文件，不为此重复PG。OpenAPI只改源，需root统一重生原`NovelSourcePreviewV1.origin`的DOCX/EPUB oneOf及新schema；没有新路由/迁移。

提交前须核source/包0漂移、`git diff --check`、`npm run data:home:check`，显式路径暂存正常提交，SHA由提交回执给root，不在自身提交中回填。中央/主线提交与共享部署由root统一；本分支没有推送master或启停原API/worker。

**PDF、OCR、EPUB2/复杂EPUB、用户真实长书材料与商业改编质量仍待**；本轮不冒完整书籍视觉等价、任意出版商格式兼容、跨端原件备份或32组全完成。原已受理写/unknown/费用身份与采用关口保持。

## root合新主线后的最终恢复补验

本段晚于作者e2ff独立31App/184Go，原记录保留。root原45d首组合4235Web/31App/185Go是前阶段；复审新增明确重存投影恢复与真实可选entity CAS后，最终完整4248Web、32普通App（52.159745s）、191Go/0skip分别通过。普通页面fixture已补真实note建立/board删除，4/7完整命令终态、原part不重写/active manifest同ID合理升版及独立B保留均核；首次32报告31绿1旧oracle失败和saved-chapter早命中缺口保留。来源十/十二字段及Go parser不变，server实体水位沿原锁/complete receipt，仅新请求明确带时生效；旧回执/旧item-only保持。源码/合同/测试3953和包201前后0漂移，实际提交/主线另见R03执行交接。PDF、真实书稿/品质与共享部署仍未过关。
