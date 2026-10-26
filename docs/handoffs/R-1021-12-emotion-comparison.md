# R-1021-12：人工局部文字比较与原句保护

2026-10-26（America/Los_Angeles）收口，保留此前2026-10-25阶段原件。承接总交接第16组、[首批四项](R-1021-12-emotion-wave1.md)、[主台历史](R-1021-12-emotion-main.md)及[长期规格](../design/2026-10-21-情绪创作系统/04-平台设计与开发规格.md)中的D-EMO-005“比较文字修改”。本号仍为情绪创作；图标任务已由root另按R-1024-04归一，不能覆盖其历史。

本轮在 `C:/Users/qianye/.codex/worktrees/unfinished-emotion-comparison/orafo`、`codex/emotion-comparison-20261025`，基已发布 `65efd8a2`。原作者已有7路径WIP、40项窄测试和多个App阶段后因容量中断；root明确授权relations接续同一自有切片，未换模型、未reset/clean或丢源码/失败。接手先只读核Git和进程，5323无监听、无本树编译/测试进程，原7路径另有`.local/emotion-comparison/resume-before/`副本。root统一中央六账、生成投影、后续主线整合；本树不改这些文件，不接管原shared/R12。

## 人怎样使用、权威与边界

普通工程工作流打开剧本编辑器→“创作意图”→“比较文字修改”。先从已保存的真实节拍选择引用，可关联该节拍的原结构问题；读取后手动写候选、标记保护范围、比较差异。只复制候选或定位原文，回原编辑器人工处理；不会保存正文、自动回填、采用、创建提案/Run、派模型或收费。

上游仍为当前获权工程/分支/实体或ScriptDocument、原情绪note与稳定block；基线冻结原source种类/ID/revision/SHA、note ID/revision、beat、原anchor与可选finding ID。下游只是本浏览器的待审文字与原编辑器定位；本机候选不是第二份权威正文、批准或命令回执。原稿或note改版后旧候选/保护保留并提示重核，不能沿陈旧引用复制或猜位置。专用多块稿按稳定block只读比较，不flatten成整篇，不把片段当全稿。

范围为D-EMO-005的**人工文字比较有限切片**，不冒称完整局部返工/明确采用链或后八项全部完成。图像区域、音视频区间、视听实见观察、真实观众反馈、媒介级返工、盲测等未因此开放；结构与逐字检查不证明语义、情绪效果或用户品质认可。普通实体/canonical raw与多块仅本轮普通App夹具实测，不能当共享主台部署/真实工作室材料验收。

## 实现与失败保护

- `web/lib/orafo/emotion-comparison.ts`：封闭本机草稿schema、exact基线复核、Unicode scalar/CRLF有界diff及保护检查。每边最多4,000 scalar，变化中段DP矩阵最多1,000,000项，原/候选都可由diff逐字重构；拒超限/NUL/无效Unicode，不静默截断成通过。粗草稿容量仍另有限，不称无限本机持久化。
- `emotion-comparison.tsx/.css`：沿原深色、输入`#1d231f`、薄荷`#b7e5ce`与原字体/44px控件，主体直接显示原文/手输候选和差异，没有新增hero。桌面双栏、390/320单栏。差异明确新增/删除/保留与原CR/LF行末标记，保护变化会拦复制，并保留此次fresh已算出的diff供核对。
- “填写需要保护的原句”用真实DOM输入：按当前显示文字**逐字且唯一**匹配，不trim、不折叠空白、不模糊匹配、不猜首处；重叠重复及显示等价但原换行不同的多处也拒。显示LF的UTF16区间只经已有`domEmotionSelection`映回原raw scalar，保存的protected quote仍含原CRLF/裸CR。原source/anchor/hash与候选raw不因此改写。
- 原句输入作为旧草稿的可选`protectionText`字段，同一private namespace/窗口writer持久；匹配失败、收起与刷新保留输入和候选。旧无此字段草稿仍可读。恢复其他基线候选时清旧selection，避免旧选区沿到另一份基线。
- 每次比较、复制或定位前重新GET核服务身份/权限代次与当前原稿/note；读取前后都比较完整CacheScope和session generation，当前owner/关闭/suspend/晚回围栏保留。fresh等待时新输入或另开比较不被旧结果清掉，关闭后旧结果不复活。撤权后拒复制，重新打开不显示未获fresh读取的本机候选；不声称已显示原文被物理删除。
- 草稿使用原`LocalEditorDraftStore`，namespace包括完整已核authority/data/access/workspace/actor与project/branch/entity，窗口writer分开；另一窗口候选不能静默覆盖本窗口。quota失败明确未保存，收起/返回仍可从当前页面RAM找回；这不是退出浏览器后的持久承诺，配额失败时整页退出/刷新恢复未验。没有暗中降低为已保存。
- textarea只把LF作为显示/浏览器输入；初始候选内部仍是原raw。实际重新输入可能改变CR/LF，跨行保护会据此拦复制，UI明确说明，原稿保持。系统剪贴板也可能转换换行，实际Windows回读按CRLF验证；不声称任意mixed换行无损编辑/跨应用粘贴逐字保证。

## 实际验证、原生操作与夹具通知分别记录

最终四生产源、三测试文件与201文件普通生产包已冻结，整仓`tsc --noEmit`及标准Vite **2750模块**actual exit0；原动态/静态导入及大包告警保留。最终纯测试选择器为`rg --files lib/orafo -g 'emotion*.test.ts' -g 'editor-draft.test.ts'`的四实际文件：`emotion-comparison.test.ts`、`emotion-design.test.ts`、`emotion-draft-cache.test.ts`、`editor-draft.test.ts`，**65 PASS，0skip，actual exit0**。覆盖raw重构/Unicode/CRLF/DP上限、保护边界、唯一/缺失/重叠重复、原句草稿兼容、source/note失效、独立writer与realm等。

静态普通App配置为 `e2e/emotion-comparison.config.ts`，testMatch仅`emotion-comparison.spec.ts`，Edge临时context、自有5323、worker1/retries0/forbidOnly。`ORAFO_EMOTION_DIST`指明确冻结包，`ORAFO_EMOTION_EVIDENCE`指新证据目录；server代理固定不可用`127.0.0.1:1`，无自动登录/真实API/worker，仅HTTP夹具GET。没有Go/API/迁移/PG改动或新后端通过主张。

最终 `final-app/results.json` **20唯一App PASS，51.195809秒，0skip/retry/flaky/unexpected/errors，actual exit0**。全部20主页面ledger为0业务HTTP写/未处理请求/页错/外跳/popup；双窗口用例的第二页也单独断言0写/页错。无模型/Runtime/费用/采用。20=原15例+新增三宽保护及缺失/重叠重复五例，不相加旧阶段重复次数。

覆盖1280/390/320的只读比较/复制/定位/关闭刷新、手输原句/原raw quote/hash/candidate保持、44px与无横溢；真实native Tab/Enter及Ctrl+A原文全选；超限和quota失败、本机恢复、多块/raw ScriptDocument、fresh note改版、403/未知realm/epoch变化、等待时新输入/另开/关闭、两个真实窗口候选、账号A→B→A旧响应不复活。复制被跨行保护拦时明确换行差异且保留diff。截图代理目视已核，不当用户视觉认可。

**原生选择与账号夹具通知不能混报：**

- 原文选择使用真实点击聚焦与`page.keyboard.press('Control+A')`，核DOM UTF16全选后实际保护原raw scalar/quote；手输保护用真实fill、Tab、Enter。最终spec没有`setSelectionRange`、伪造selection/input事件或直接写组件状态。
- 账号A→B→A仍由原作者夹具派发`StorageEvent`通知，然后实际等待fixture `/auth/session` 的确切A/B body及界面代际变化；它证明这些客户端守卫路径，不是实际登录或浏览器原生跨标签页storage通知验收。计划中的第二真实window通知尾修在容量中断前**没有落盘/没有运行**；root明确允许先提交此已完整通过版本，不把计划算完成。
- 旧readonly鼠标/方向键诊断与原作者/root纯HTML Edge诊断另列，不据此冒产品红或任意局部鼠标选择已验。本轮明确验的是native全选及DOM填句的局部保护两条路径。

## 证据、真实失败与交付

所有原件只在本树`.local/emotion-comparison/`，不提交日志、截图、浏览器资料或bundle。保留原作者全部app/unit/type/build阶段，以及本轮`manual-unit-red.log`、`manual-app-red/`的缺功能真实RED：原helper缺失、新320填句控件不存在；新增后同DOM三宽及无匹配/重复通过。旧`app-second`、quota/auth/selection诊断等不覆盖成最终通过。

本轮`resume-app-final`为19pass1fail：native Ctrl+A选区和raw quote已经成功，失败仅在后半直接fill与当前DOM显示完全相同的LF值，React没有一次值变化、内部candidate仍正确是原CR/LF，因而期待“保护已改动”不成立。这不是产品红。改成真实候选A→临时B→重填LF A，并先核本机candidate确为LF，再判断CRLF差异/复制拦截；未更改产品归一化或注入事件。`resume-app-sealed`20pass后按root要求补复制提示/保diff，最终`final-app`再全20实际通过，两阶段不混。初次本轮unit选择器误带不存在文件仅实际2文件30pass，未报成四文件；最后65项选择器由真实文件清单生成。

最终raw/canonical-LF源清单在 `.local/emotion-comparison/final-manifest.json`：四源SHA256 `969a160ce9d3832dcd5a02a1a35d8cf3a836d33a49fbb3509f9052f617d0c37e`；三测试SHA256 `3496ecb8e93864b345aadf76e6e8982f407032610bd31dc38a9de8071f3593ed`；201包SHA256 `45f3b844dc121cadf54c64b2d1c0d30f52af809f2c62f5a1f63f86bda40aaf17`；清单SHA256 `eeb52eeedc656a3b649dc4694dc900153788b1aa3e9eec847acbd306959006f4`。最终App报告SHA256 `6430ed35425b448e00cbb8d9149357f9b11ac7db188de8e3d70dc7ec25e9bd74`，`final-results-summary.json`含20个ledger摘要及0bad。提交前已核源/测试/包0漂移，5323无监听、无本树测试/编译进程。

只显式暂存四源、三测试、本固定交接，运行`git diff --check`与`npm run data:home:check`后正常提交；SHA由实际回执给root，不回填自身提交。root负责与新master集中整合、复验、中央进度和GitHub主线交付；本分支未共享部署/推master。D-EMO-005本人工比较切片可按实际边界前进，余下情绪功能、专业语义/媒体/观众品质继续另记，不把本批当总32组全完成。

## 2026-10-26 最新主线集成与输入 ABA 收口

本段为当前验收，前文65项/20App与合成StorageEvent属于原候选的历史证据。root从fresh `81ee1f20` 在独立 `C:/Users/qianye/.codex/worktrees/sync-main-delivery-20261026/orafo`、`codex/doc-review-completion-20261026` 接入 `85669ea5` 为 `99ca04b6`。本次只读原 `unfinished-completion/orafo` 两项WIP，保存精确patch后在本独立树应用；没有修改原树、其HEAD/index或运行数据。CodeGraph目录未发现，按OpenWolf索引与buglog核查后继续。

旧实现只比较草稿JSON，同值A→B→A使旧比较、复制或“另开比较”误以为输入未变。已保留原WIP的单调 `inputVersion`：候选、保护文字/范围、目标节拍/问题、显式恢复和另开基线均使代次前进；比较/复制/定位/另开同时检查原owner、session generation、request、输入代次及完整草稿。另补原WIP仍缺的start成功与拒绝晚回统一围栏，旧错误也不写入当前输入状态。没有改变原稿、note、source基线、候选namespace、费用或采用规则，没有新增样式。

| 验证 | 当前实际结果 |
| --- | --- |
| 原候选真实输入ABA | `.local/emotion-comparison/aba-red`：3/3真实失败；compare/copy复活旧diff，start将手输A覆盖成原文，原件保留 |
| 原WIP的另开拒绝ABA | `start-error-red`：1真实失败；旧403晚回写入新输入alert，补start完整输入围栏后关闭 |
| 当前纯测试 | 真实文件清单的4文件65 PASS/0skip，actual exit0；不计不存在的选择器 |
| 当前类型与标准构建 | `tsc --noEmit` exit0；标准production build **2751模块**/201包文件exit0，原动态导入与大包告警保留 |
| 当前普通完整App | `integrated-final2-app/results.json`：**25/25 PASS，61.251488秒，0skip/retry/flaky/unexpected**；25主页面ledger均0业务HTTP写/未处理请求/页错/外跳/popup；服务日志0代理错误 |
| 冻结回读 | 7受检源码/锁文件、3情绪测试与201包原字节清单；生产输入与包均0漂移；第二窗口ledger另核0写/未处理/页错/外跳/popup |

25个唯一用例为原20个加比较、复制、另开、定位四个输入ABA与一个另开拒绝ABA；原账号用例改为两个真实窗口。原权限用例内补来源对象撤回后拒复制、保候选和自有剪贴板，再恢复自有夹具核403撤权，没有从真实数据库删除原稿。复制ABA同时覆盖fresh GET等待时尚未发起复制和已经交给原生剪贴板后的延迟回执：前者不写剪贴板，后者不显示当前已复制或复活diff。已发出的系统复制不能由后续编辑撤回，不声称取消了该已发生的原生效果。

当前账号ABA由第二真实页面的 `localStorage.setItem` 发出原通知key，第一页实际收到两次 `isTrusted=true` 的浏览器storage事件，分别等待fixture `/auth/session` 的精确B/A body与界面切换，最后释放旧A的原GET，原A候选保留且旧结果不复活。`native-account-notices.json`保留两次通知和通知页ledger。当前spec无`dispatchEvent`、`new StorageEvent`或`setSelectionRange`；证明的是原生跨窗口通知和客户端身份围栏，身份响应仍为隔离HTTP夹具，不冒真实账号登录/共享服务验收。

首轮完整 `integrated-final-app` 同样25PASS，但旧双窗口用例关闭通知页时留下1条目标为固定拒绝地址 `127.0.0.1:1` 的GET代理错误，原日志保留；仅补两个第二页收尾的networkidle等待，并在相同未变生产包上完整复跑为上述final2。最初错误使用Vite `--root` 选项被CLI拒绝，随后改在web工作目录使用下列实际命令；该失败没有生成包或操作服务。

```powershell
# 本独立树的 web 目录；明确关闭自动登录，标准production构建。
$env:ORAFO_DEV_AUTO_LOGIN = 'false'
node ../node_modules/typescript/bin/tsc --noEmit
node ../node_modules/vite/bin/vite.js build --outDir C:/Users/qianye/.codex/worktrees/sync-main-delivery-20261026/orafo/.local/emotion-comparison/dist

# 回到本独立树根目录；5323/API target 127.0.0.1:1，不连共享API。
$env:ORAFO_EMOTION_DIST = Join-Path (Get-Location) '.local/emotion-comparison/dist'
$env:ORAFO_EMOTION_EVIDENCE = Join-Path (Get-Location) '.local/emotion-comparison/replay-app'
node node_modules/@playwright/test/cli.js test -c e2e/emotion-comparison.config.ts
```

依赖只用junction复用原 `unfinished-completion/orafo` 的node_modules与web/node_modules，包锁SHA256相同 `aff135a062995a238750e8768f0a838738cd21043156abc29e7c9491afa232b1`，React19.2.6；没有安装/改写依赖。此冻结包包括root另行封好的page.tsx manual参数和Vite显式host窄补；其WebMCP专项另记，不算情绪25项的一部分。后续其他功能新包的验收须按新包分别记录，不能把这里的旧包SHA当新组合。

本机原件为`integrated-typecheck.log`、`integrated-build.log`、`integrated-final2-app.log`、同名报告目录与`integrated-final2-manifest.json`。报告SHA256 `3a8e4932f8af87d5fa3f77285d08214198ee3cab5af4c73a54670f982a1773d3`；清单SHA256 `746ea9e4c51a7ce0a43058845aad47e6faf572fc3ce2e5b7675aaf0f151c9f34`。当前component raw SHA256 `c653c721fe0bd8e099e30afacbf86e0db4df1ebfe3413efb6326147dacf889ae`，spec raw SHA256 `d7611296a9167cd29b995dbb2bb50c8fd69bc0d18f6ea3e9b440a92b73225ecd`。5323已无监听，阶段红/绿和旧manifest均保留，不提交证据或bundle。root统一buglog、中央记录与提交推送；本段完成的是有边界的人工文字比较和ABA修复，不宣称共享部署、真实工作室书稿/商业情绪效果或用户视觉认可。

当前人工文字比较入口读取固定原文版本，明确输入候选和保护原句后显示差异；A→B→A、账号与来源变化使旧比较/复制/定位/另开及拒绝晚回失效。比较不保存原稿、不调用模型、不自动采用；65单元与25普通App为本轮隔离证据，媒体区域、自动返工、观众反馈、共享部署及作品品质仍未验。
