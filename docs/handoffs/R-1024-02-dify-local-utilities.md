# R-1024-02 Dify工具收集与本机重写

## 任务与对话

2026-10-24 Asia/Singapore，本聊天用户原话节选「还有去dify工具github仓库好好收集一下好用的工具 重写到我们工程」。新增实际工具能力单列R-1024-02；前半句详情视觉否定继续R-1023-08，不把旧视觉当认可。记录是本聊天摘要，不冒充全文。工具筛选由代理按现有创作者流程落实，不记成用户逐个点选。

任务树codex/tools-dify-20261023从2d51562d安全快进GitHub90d52ccf；原共享master/WIP/运行数据不接管。主仓origin为GitHub，正常提交推送、保双方，不向Gitee同步。根负责目录/宿主/面板/依赖与最终整合；helper代理只负责新utility catalog/engine及测试，研究代理只读官方仓库。

## 系统关联与范围

| 必答项 | 本轮接入 |
| --- | --- |
| 用处 | 创作者整理长文、结构化材料、图表或分享内容时，可在工具页完成一次确定性处理并复制/下载结果，减少离开工程使用临时网站 |
| 位置与复用 | 现有#tools目录及搜索详情继续用DirectoryTool；本机处理与原12项创作工程配方分流，不伪装模型服务或占用NewProjectInput.kind |
| 上游 | 用户明确粘贴的文本/JSON/表达式及参数；不自动读工程正文、浏览器秘密或模型配置 |
| 下游 | 结果直接供用户复制或下载，再由用户在原创作流程粘贴/导入；不自动写正文、创建工程、调用Run或采用 |
| 接入 | 新增本机工具定义、有限执行器和输入输出面板，hash可直达；纯浏览器处理，无新服务/API/DB迁移。正则在独立Worker限时执行，二维码用成熟本地库 |
| 验收 | 从目录找工具、详情进入、填真实示例、执行得到结果、复制/下载及返回；核错误/大小/范围限制与旧12配方/6连接、详情焦点和手机短屏 |

拟首批重写文本分块、JSON字段提取、正则提取、安全数学表达式、柱状图、二维码；按官方真实I/O核查后实施。字符分块不声称token等价，受限JSON路径不冒充完整JSONPath，SVG柱状图不冒充ECharts，配置/安装/收费/联网能力不假接。资料来源、边界和实际结果随后补记。

## 当前状态与交付

实施中，暂不当普通入口已可用。原12配方、6模型/引擎、manual/pending/unknown/费用/采用权限保持。未安装Dify插件或SDK、未调用外部供应商；本机前端更新须沿fresh运行冻结源最小兼容叠加，不将90d52ccf及119/120整包部署。主服务/数据库/后台任务不启停。验证、截图、候选和Git交付按真实回执补记，数据产物留本机。


## 官方来源核查与重写差异

研究于2026-10-24固定官方仓库commit `1025c7471c5eb7f4a880e16390aba4f2193ca97b`。以下按每个实际Python实现与同名YAML参数合同核查；只参考功能合同后独立本地重写，不复制Python/SDK/图标。官方适配器根[LICENSE](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/LICENSE)为Apache-2.0，不把适配器许可扩展成模型/引擎许可。

| 首批 | 官方实现 | 实际上游行为 | 本机重写边界 |
| --- | --- | --- | --- |
| 字符分块 | [源码](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/general_chunk/tools/general.py) / [参数](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/general_chunk/tools/general.yaml) | text/分隔/最大token/重叠→块数组；tiktoken/transformers | 本机按Unicode字符计数，size/overlap明确校验，不声称token或场次识别等价 |
| JSON字段提取 | [源码](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/json_process/tools/parse.py) / [参数](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/json_process/tools/parse.yaml) | JSON+JSONPath→值/数组；jsonpath_ng | 支持$.字段[索引]与带引号键的受限路径，保持JSON类型；复杂JSONPath明确拒绝 |
| 正则提取 | [源码](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/regex/tools/regex_extract.py) / [参数](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/regex/tools/regex_extract.yaml) | Python re.findall(expression,content) | JavaScript gimu语法/捕获组/index，最多500项，独立Worker超时1.5秒终止 |
| 数学计算 | [源码](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/maths/tools/eval_expression.py) / [参数](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/maths/tools/eval_expression.yaml) | NumExpr表达式→数值；numexpr | 有限语法解析及白名单函数，不用eval/Function，不兼容完整NumExpr |
| 数据图表 | [源码](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/echarts/tools/bar.py) / [参数](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/echarts/tools/bar.yaml) | 标题/分类/数据→ECharts配置代码，上游不产图片 | 按真实数组独立生成可下载SVG柱状图，有限数/等长/转义，不声称ECharts兼容 |
| 二维码 | [源码](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/qrcode/tools/qrcode_generator.py) / [参数](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/qrcode/tools/qrcode_generator.yaml) | 内容/边距/容错/可选嵌图→PNG；Python qrcode/Pillow/pypng | qrcode1.5.4本机生成PNG，保安静区，未实现嵌图不展示 |

继续收集但本轮未接的有用工具：

| 工具 | 创作用途 | 接入条件与现状 |
| --- | --- | --- |
| [Tavily](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/tavily/tools/tavily_search.py) | 资料检索和网页提取 | API key、网络和账户配额，可能计费，未接入 |
| [PaddleOCR](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/paddleocr/tools/text_recognition.py) | 图片/PDF转文字 | 官方实际接AI Studio云API，需要token，不当离线OCR |
| [Fish Audio](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/fishaudio/tools/tts.py) | 旁白/配音 | API key、网络、可能收费，不扩大为声音克隆或本轮配音能力 |
| [ComfyUI](https://github.com/langgenius/dify-official-plugins/blob/1025c7471c5eb7f4a880e16390aba4f2193ca97b/tools/comfyui/tools/run_workflow.py) | 已有工作流/节点/模型的图像制作 | 需实际运行引擎和权重，本轮不下载/启执行；引擎GPL-3.0与适配器许可分别核对 |

第三方二维码依赖使用成熟JS库soldair/node-qrcode1.5.4（MIT），浏览器路径只用本地canvas输出，实际依赖及许可留在lock与THIRD_PARTY_LOCAL_UTILITIES.md；未使用上游Python环境。未调用上述外部账号或付费API。

## 操作与完成标准

| 操作 | 输入 | 输出和继续使用 | 范围 |
| --- | --- | --- | --- |
| 文本分块 | 粘贴原文、字符数和重叠数 | 保持文字与范围的分块JSON | 按Unicode码点，最多200块；字符不当token |
| JSON字段提取 | JSON与明确字段路径 | 保持JSON数据类型的结果 | 只限受支持路径，自有字段/原型/深度/安全整数守卫 |
| 正则提取 | 文本、JS正则与gimu标志 | 匹配文字、捕获组和位置JSON | 独立Worker限时终止，最多500项；UTF16索引 |
| 数学表达式 | 受支持的算式 | 有限数值文本 | 白名单解析，不执行代码；浮点而非精确账务 |
| 数据柱状图 | 含标题、标签和数值的JSON | 预览和下载独立SVG | 最多50项，等长/有限数/负值/文本转义；非ECharts |
| 二维码 | 文本或链接、纠错和留白 | 预览和下载PNG | 本机编码，不打开链接或嵌图；四纠错实际解码核对 |

每项均从#tools目录进入本机输入输出面板，明确执行后复制或下载；浏览和填例不创建工程/Run/采用记录。普通入口实际验收结果随后记。

## 实际实现与本机验收

已从原#tools目录接上6项本机工具，创作工具总数18（原12+新6），「文本与数据」分类显示6；模型/引擎连接仍6，不把本机处理注册成Agent/Runtime工具或安装Dify插件。新增独立catalog/有限执行器/Worker与本机输入输出面板，原LocalTool.kind、ToolPreparation/manual创建、权限/pending/unknown/费用/采用代码保持。根另逐段对比实际R7冻结local-tools.tsx，只有本轮联合目录/分流和面板接线差异，未覆盖私有运行扩展或帮助导航。

| 实际主站操作 | 结果 |
| --- | --- |
| 文本分块 | 46个Unicode字符，size20/overlap4得到3块及原范围；JSON下载解析内容一致 |
| JSON字段 | 原示例路径提取「雨夜来信」，原型路径明确拒绝，无旧结果残留 |
| 正则 | 镜头01/02两匹配、捕获组与index0/11一致；32个a加!的灾难式表达式1.5秒终止，之后普通示例仍可得两匹配，未卡主页面 |
| 数学 | round((8+6+10)/3)实际8，除0明确拒绝；不执行代码 |
| 图表 | 8/6/10实际三柱SVG预览；下载SVG逐字等输出；阴性/范围/注入与极端值由原23项helper专项核 |
| 二维码 | L/M/Q/H四等级PNG真实编码/解码均过；本机实际生成512px图片亦可解码。首试data URL下载IAB未产生下载，修为本地atob→Blob URL后真实下载utility-qrcode.png，8647bytes/512×512，jsQR解码恰为https://example.com/creative-work，不把前轮预览当下载已成功 |
| 复制 | session clipboard API回空，改以原生Ctrl+V粘贴回本工具输入实核，恰等复制的JSON文本；不把API空值当产品失败或只凭提示报复制通过 |
| 手机 | 390/320实际body386/315，workspace353.6/283.2单列，二维码260/224宽，输出/说明末尾可读，无横滚 |
| 原流程 | 原12定义不改，实际420工具抽屉保持；原文字连接准备动作进#tools/service-text，标题/要求为空、创建disabled，未填写/提交，不建工程/Run/模型/采用 |

主仓和883冻结候选TypeScript通过，4文件51项helper专项通过（含新增23项，不将多轮相加）。独立审阅发现剪贴板异步晚回执缺代次检查，已在await成功与失败两支核alive/generation。第一次SVG安全测试误将已转义onload文本当属性，已收紧为可执行标签/属性断言后23/23，不虚构真实注入失败。首次正式Vite2589模块/12.20秒通过；下载修复TypeScript再过，阶段15.15秒后补显式列表标记，最终Vite2589/7.91秒通过。最终浏览器console error为空，仅视口非真实手机/全站或收费生成验收。

### 两次最小Web更新与保全

实际基线为并行帮助R7已部署source875，非旧R4的866；本轮13精确overlay为5原输入变化和8新增，其余870逐byte保留，最终883输入/201新包（含独立Worker和分发MIT许可）。首轮Web228发布并独立回读成功，旧帮助/套餐/8前端历史字段及2441nonWeb保留；PNG实页失败随后只叠workbench TSX与目录CSS两源，另外881输入逐byte保持，再最小补Web。首轮原件/成功回执保存在download-fix/r5-success-evidence，失败与修复分开记，不冒充一次全过。

最终230Web每份bytes/hash及独立HTTP主页/主JS/CSS/Worker/许可均200且同磁盘/manifest；2441nonWeb完整对象、8旧frontend元数据和全部既有顶层字段保留，追加frontendDifyToolsUpdate及随后frontendDifyToolsDownloadFix。API77556/worker21796/Web3948/controller14436、parent/命令、两个exe及running/launch/preview三配置hash全保；后台原本启用，未由本轮启停，无DB命令/迁移、供应商或费用/采用/unknown重派。90d52ccf以及119/120只是Git源码，不当全量部署。

最终index SHA256 1e702038eded55a07814f3161345967368e6a01d8990deacfc6c5f389eb9977c，manifest SHA256 02bec67769f4fa321879bce08787525f6f68cd75da096c59b9d9d11a1e6d4aae。候选/两次部署与独立回读、真实PNG及解码、browser-visual-checks、detail-browser-checks、console与截图均留原目录.local/dify-tools-r5-20261024及download-fix，不入Git。工具已接普通本机入口，有边界：受限语法/大小、仅页内输入、外部4项待配置，不自动流入工程或Agent；视觉仍待用户评阅。最终Git正常提交/合并/推送和远端按实际历史回读，不为把自身SHA写进自身提交反复改写。

编号校正：本轮准备期间暂用R-1024-01；fresh fetch发现并行已提交资源用途标签占用该号，故未提交本机工具统一校正R-1024-02，非用户改口。已发布私有R5回执里的task标签R-1024-01为当时临时别名，运行原件不回写。正常合并保远程标签/导演源码；其新增业务不因Git合入而宣称已在当前本机冻结前端/后台部署。源码许可说明仅对应交接路径和编号的行政修订，不改已验工具行为。

本轮业务aee591a0后fresh GitHub前进到2f70c24b，正常merge保资源用途标签R-1024-01和导演流程。未提交本机工具号已校正R-1024-02，非用户改口；六文档逐hunk并集，5份OpenWolf保双方，buglog812原对象/字段全保并追加私有buffer错误为813。foundation保全部远端条目及本轮2变6增，plan保R02专项，4投影从合后权威再生并检查115模块/102需求/767细项/312关系。70份未触及远程变动路径严格byte或LF归一全等。目录R5布局与aee逐字符串核对，仅适配共用ResourceTags；远程标签搜索/交集/计数/reset/工具和连接详情标签保持，新6工具也补真实用途标签及目录语义测试，不改原engine/workbench/host执行。合后8文件66专项、完整前端类型与Vite2.94秒通过；仅源码整合，不为Git合并重部署主站，已验本机230Web R5/后台116和原数据/程序配置保持，远程标签/导演/121未据本轮宣称已部署。当前Git正常合并提交、推送与远端回读随后按实际历史留证。
