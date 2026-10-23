# R-1023-05 Go固定包与路由验证修复

2026-10-23，Asia/Singapore。用户原话“把剩下的 5 项 Go 失败和路由复查超时也处理好，验证通过后提交推到 GitHub。”本记录是可见任务摘要，不当完整聊天导出。

## 范围、来源与系统接入

开发者检出→固定包严格校验/Go测试→真实Chi注册路由→CLI离线目录。权威仍是原manifest、文件hash、角色方法canonical硬锚及真实HTTP注册；仅文本目录元数据规范CRLF，不规范或放宽不受信包输入。没有新业务对象、模型调用、数据迁移或共享服务部署。

原主目录基线2041f1a5，原目录起始tracked清洁；第一次全Go实际执行后另一任务开始写认证/开发者授权，导致vet读到缺projectSession的半组源。保留其现场，本任务复用已附干净工作树C:/Users/qianye/.codex/worktrees/github-default-20261023/orafo、分支codex/go-validation-20261023，从最新6f448d2f继续；2041到6f仅他人创作设计文档，无生产Go差异。R06/R07与R03/R04历史完整保留。只复制冻结的本任务源码，集中记录从最新主仓重演，原目录活动WIP未合入或重置。

根负责集中记录/JSON/投影与Git，固定包代理认领包属性/测试和fixture依赖次序，路由代理认领稳定命令/目录摘要/OpenAPI测试，独立代理核验六路原始字节和旧副本升级。Go编译/测试按窗口串行，外来Go进程不停止，不能声称宿主独占。

## 最终改动

- backend/skills/.gitattributes固定九包发布字节，185文件为45 LF/140 CRLF；原loader、manifest、资源Git blob、SHA常量均无改动。新测试同时检查嵌入和磁盘九包，并拒绝manifest与SKILL.md分别翻换行，共28项父/子回执。
- harness属性仅固定character_method_package_v1/v101两JSON为已有LF，恢复旧8936fd51…方法硬锚。研究/访谈其他7资源保持本隔离树初始字节；research v201无显式发布SHA且历史Linux安装未核，不借本次统一它的定义。
- 固定cmd/cli-routes原样遍历实际Chi路由，替代随机临时main包路径；仅该子进程GOMAXPROCS最多4、go -p=2/-buildvcs=false，120秒超时不变，无旧路由回退。OpenAPI/harness源码/目录生成比较仅规范CRLF，真实字段/格式/顺序变化仍拒绝。目录再生只改变来源元数据，operations/components深等。
- OpenAPI测试保两次MarshalIndent生成a/b原字节确定性；磁盘fixture规范Git CRLF后仍严格比原生成字节，值/顺序/缩进/loneCR四负例保持。没有重生或修改业务OpenAPI。
- 两封面测试文件仅前移已有fixture初始化：原productionFixture无PG时先按既有条件Skip；有实际PG且夹具完成后，原renderer Fatal/profile/render检查保持。无新增Skip、假renderer值或放松探测预算；4例不称真实PG/Linux验收。

## 实际验证

- 隔离最终源：GOMAXPROCS=4 go test -json -p 1 -parallel 1 -count=1 -timeout=10m ./...，exit0，2573个pass事件、1443个原环境条件skip事件、0fail；459秒。包括父/子测试事件，不能称全业务场景已真实验收。
- 原指定5项逐项实际PASS：StoryShortActualPackageFixedManifest、SeriesAdaptationPackageImmutableDeclaredResources、StoryShortV020FixedExecutableAndOldVersionUnchanged、NarrationReferenceUnionStrictClosedProfiles、BuiltinMethodsAndRequiredChecks。九包28项、两角色canonical、OpenAPI确定性与四负例均通过。
- 原目录修复后catalog check连续2.756s/1.303s exit0；隔离最终源再次check exit0，685操作/627路径/1822schema，补项/未注册均0，注册摘要f32eb2db…保持。源码LF摘要94695016…，harness规范摘要1827193c…；旧29c788…是混合换行采样，不当新业务内容。
- 同依赖种子的应用冷缓存（只种519个标准库/第三方archive、不含orafo包）默认59.383s与受控33.611s均exit0、685路由且输出SHA同；不是完整Go安装空缓存，也没有复现历史120s失败，不能唯一归因为内存。稳定路径/并发边界改善复查，保失败显式与原超时。
- CLI完整169通过/4原条件跳过；187资源在autocrlf=false/true/input的checkout与archive六路全187/187字节数/SHA匹配。新clone及归档无需重算发布hash；旧副本保全刷新按CONTRIBUTING。
- 首轮原目录全Go2567过/1439skip/5fail中，原指定5全PASS；新增失败为4缺renderer前置和1fixture CRLF。第二轮隔离2562过/1443skip/4fail为角色canonical与两个媒体探针临时错误。两媒体失败串行最窄10.558s复验通过、最终全量通过；原5秒探测预算、生产检查、负例及原始失败日志保持，内部瞬时执行原因未确证。

## 环境、证据与交付边界

当前没有专用Linux renderer与测试PG，本次未启动Docker/WSL或绕过此前PG审批。4封面例的原DB条件跳过发生在连接/网关/FFmpeg前，未实际生成Canvas证据；其他数据库/沙箱环境条件也照原逻辑保留。原目录仍有别人的认证/品牌/创作WIP，已提交修复从GitHub主仓取得，不能把其活动树称清洁或全测冻结。

自动审批以blocked by policy拒绝移动原目录backend/.cli-route-audit/main.go并删除空目录，未提供详细原因，命令未执行；诊断文件原地保留、排除提交，无后续移动/删除绕过。自有Go/Node测试进程结束，私有cache/日志留.local，不进Git。

私有证据：原目录.local/go-route-audit/{cold-comparison,final-directory-verification}.json；本集成树.local/go-validation（first-original、second-isolated、最终Go/CLI/媒体日志及冻结产品manifest）、.local/harness-release-byte-review/narrow-character/matrix.json。未把本机证据目录当另一台已同步。原187资源semantic/blobChanges均0。

旧副本实验：只快进属性后true140/185、false45/185且可status clean；保全移开→缺失路径restore→明确路径renormalize后185/185且write-tree不变。restore/checkout-index --force单独不保证重写。archive是否应用属性以本机Git2.54实测为准；官方archive.c调用convert_to_working_tree，初步相反假设已纠正，未扩大成140资源换行提交。

按明确路径暂存并运行features:build/check、data:home:check及diff-check后普通推GitHub，不强推、不改已发布历史。实际交付SHA以Git历史和最终ls-remote为准，不为嵌入自身SHA反复改写。

## 合入已发布并行任务后的最终复验

本轮修复在6f基线的提交e83c2bbc通过原验证后，普通合并已发布9a3e1bc3；包含R08工具目录和R09开发者中心，未采用原目录未提交文件。共享origin/master在检查和合并间又被其他任务推进，按MERGE_HEAD实际SHA核对了全部生产差异。旧2573/1443结果保留为合并前时点；本节为最终交付树回执。

双方Markdown插入和台账历史逐hunk保留；buglog/foundation按ID保双方，源锚点全部唯一；生成快照先用合并前有效副本作输入，再由合并来源重建四投影，无手改生成结果。12产品文件除catalog均保持原冻结SHA；catalog代码骨架两边同，用本轮脚本再生后operations/components与已发布R09完全相同。185包资源和两角色JSON原blob未变。

R09增加Session required developer和7条Council权限说明，实际685操作/627路径/1822schema及路由摘要保持；新OpenAPI LF摘要ca8b6bfb1c3d1e15801ac0c75b81e072558399243ef8f6a3f6895ea203d51391，runtime摘要仍1827193c…。枚举不执行新鉴权中间件或请求，没有PG/HTTP/模型调用。

最终2301个backend文件在全量执行前冻结并于结束后逐SHA核对不变。合并后同一串行命令全Go exit0，2674 pass / 1443 原条件skip / 0 fail，用时309秒；原5项全部实际PASS。CLI再跑169 pass / 4原条件skip / 0 fail；真实catalog check及features/data-home检查在最终暂存前后完成。R09前端源码无手改，原任务前端类型/构建/浏览器回执沿R09交接，本轮不冒充重新验收。四封面原PG前置仍只skip，未部署服务。
