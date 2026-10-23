# R-1023-06 画布工作台入口恢复

## 任务与分工

用户2026-10-23（Asia/Singapore）原话「画布工作台页面打不开了 你看看怎么回事」，地址 http://10.88.0.6:5173/ 。本记录为本轮摘要，不是完整聊天导出。

本机10.88.0.2，目标服务在DESKTOP-N1GVQUH / 10.88.0.6。根Codex负责修复、真实浏览器与集中记录，两名子代理分别只读检查服务和分析源码；前端代理随后认领web/app/main.tsx及新的browser-crypto实现/测试。原master的R-1023-05及其他未提交内容保持；本任务从GitHub基线2041f1a5创建独立工作树和codex/canvas-http-uuid分支，主仓origin仍为GitHub，默认origin/simple，不操作Gitee。

允许范围为UUID兼容层、入口接线、针对测试、需求/进度/交接及生成投影。恢复页面不增加模型调用、收费、采用、unknown重派、数据库迁移或共享API/worker启停权限。

## 系统关联检查

| 项目 | 接入 |
| --- | --- |
| 用处 | 已登录创作者点击侧栏画布工作台，应能创建空白项目并进入故事板 |
| 位置与复用 | 前端浏览器启动兼容；复用现有crypto安全随机源与原项目Store，不另造项目或命令协议 |
| 上游 | 侧栏onCanvas → commitNew → Store.create → createProject；创建种子时需要UUID |
| 下游 | 原项目创建/快照/命令/幂等身份，进入现有workbench继续编辑 |
| 实际接入 | main.tsx在业务模块求值前补齐缺失randomUUID；已有原生方法保持，无安全随机源时拒绝，原权限及服务不变 |
| 验收 | 单元验证原生保留与安全随机UUID，再在同一内网HTTP登录态点击普通入口，核对可见故事板、必要保存/回开及零收费生成 |

## 当前证据

- 根HTML及Vite client正常；从main.tsx递归367个模块全部HTTP200；同源auth/session回401说明Go代理可达。不能以8790不对外监听判断停服。
- Chrome复用现有登录Cookie，首页正常；点击「画布工作台」可复现「正在打开画布…」及「创建失败，可以再试一次」，没有进入编辑器，console没有未捕获error/warn。
- 源码createProject在POST之前直接调用globalThis.crypto.randomUUID，后续Store、projects、diff和画布组件也直接依赖该方法。HTTP非localhost不提供原生randomUUID，与现象吻合；仍须用实际修复前后页面和网络证据核实，不把受限浏览器evaluate缺字段当真实Crypto能力检测。
- SSH可通过既有公钥认证，但首轮hostname命令无响应；尚未修改远端源码或服务。

## 验证与下一步

| 验证 | 实际结果 | 未覆盖 |
| --- | --- | --- |
| vitest run lib/browser-crypto.test.ts | 6项通过；原生保留、receiver、v4/variant两极位、每次独立随机、重复安装、无源和源失败拒绝 | 不代替目标机普通入口 |
| npm run typecheck；隔离树npm run build -w orafo-web | 全类型通过，Vite2501模块构建通过；产物含兼容方法 | 产物仅本机.local，不冒充部署 |
| Chrome真实http://10.88.0.2:5197临时检查页 | isSecureContext=false，修复前randomUUID=undefined、getRandomValues=function；导入后randomUUID=function，真实createProject种子UUID合法，128个独立UUID通过 | 同类内网HTTP环境，非目标10.88.0.6普通Store/服务验收 |
| 独立子代理审阅a17487ac | 安全随机、位掩码、原生保留、ESM启动顺序及构建兼容无阻断问题 | 未替代浏览器回开 |
| features:build及features:check | 109模块、94现行需求、660细项结构检查通过 | D-PROD-104源锚因本轮模块行变化重新核对；不从父模块升细项进度 |
| data:home:check、git diff --check | 源码提交前已通过，记录提交前再检查 | 运行证据和构建留本机 |

SSH公钥认证成功但普通命令、TTY命令及SFTP均在会话阶段超时，未写远端、未改变运行进程。随后直接读取远端main.tsx仍HTTP200且未导入兼容层，故当前远端尚未恢复。

用户确认「能执行，可以在那台机器接着操作」，已给出目标机开发工具可直接执行的接续指令如下。

> 拉取GitHub分支codex/canvas-http-uuid，审阅提交a17487ac。先备份运行源目录中的相关文件并保留未提交改动，再新增web/lib/browser-crypto.ts、在web/app/main.tsx首行接上它，补入对应测试。不要覆盖整目录或重启后端、worker、数据库。刷新http://10.88.0.6:5173/，点击画布工作台确认能进入，并回报结果。

远端接手者先核对运行Vite的实际源码目录及main差异，仅消费这3个源码路径。首次成功点击会按正常入口创建一个空白项目；不要在无法确认原创建结果时反复点击。成功后核对可见故事板、保存/回开及零模型调用，再将本行远端未验边界前进。当前并行master的R-1023-05由原负责人收口，本分支不直接推master；后续集成人按路径合入源码和集中记录，重建投影，不覆盖其文档和日志。

## 提交与交付

源码提交a17487ac619c2f466900c68824672fc98b2a63f2已推origin/codex/canvas-http-uuid，git ls-remote回读一致；该提交仅3个前端文件。集中记录另作后续提交，同一任务分支交付，实际记录SHA以Git历史为准。隔离树只收本任务文件，原master的R-1023-05未提交源码、文档、日志、独立仓库和证据不夹带；原目录暂借验证的3个前端路径按SHA守卫清理本任务改动，不撤他人修改。交付不是远端部署。

首次临时验证器曾有依赖相对路径错误，以及.codex工作树根被现有fs deny正确拦截，均只修本机临时检查器：改正常包导入和同hash普通源码根后通过；没有修改产品文件系统保护。任务自有5197检查服务验完停止，不碰5173、8790或其他服务。

## 2026-10-23 Asia/Singapore 接续：直接重试SSH并应用

本轮用户原话「你再试一下 SSH，直接在 10.88.0.6 上应用修复，确认画布工作台能正常打开。」这是同一R-1023-06的实施与验收接续，不是改口或新的功能编号；用户已明确授权由本聊天在目标机直接应用已验证补丁，不再仅交给目标机其他工具接手。以上首轮SSH失败及未部署记录保留为历史证据。

根Codex认领SSH、实际运行源核对、备份、最小应用及普通页面验证；记录代理仅维护本文件。仅消费a17487ac的3个前端路径，先核对目标机当前分支、差异及实际Vite源码目录，再备份受影响文件并保留全部其他改动。不会因应用此补丁整分支覆盖运行目录，也不会夹带后续开发者中心、后端或其他任务源码。原API、worker、数据库、模型调用、收费、采用及unknown原ID边界保持。

| 本轮检查或动作 | 实际结果 | 尚未覆盖 |
| --- | --- | --- |
| SSH重试与目标机身份/运行源核对 | Windows OpenSSH默认30秒有界重试及命令级IPQoS=none重试均在认证后超时。任务.local内的Paramiko5.1.0使用严格known_hosts、RejectPolicy和既有id_rsa，0.52秒完成认证、0.66秒收到CHANNEL-OPEN ACK；aes128-ctr / hmac-sha2-256协商正常，但hostname的exec-request没有ACK。新连接SFTP在0.51/0.66秒完成相同步骤后，subsystem-request同样没有ACK，20秒watchdog关闭连接 | 能确认认证和会话channel建立，不能确认任何远端命令执行成功；目标机当前分支/源码路径、5173实际进程及文件差异尚无法读取 |
| 备份并应用前端兼容层 | 未执行。零远端文件读写、无服务操作，源码候选仍为a17487ac；没有把SSH认证成功或channel ACK当补丁已写入 | 备份位置、实际应用及前后文件摘要/保留差异全部待做 |
| 10.88.0.6普通画布入口 | HTTP读取main.tsx?raw返回200，仍无browser-crypto导入；本轮未应用补丁，目标画布尚未恢复 | 普通入口成功、可见故事板及必要回开仍待验证；本机HTTP检查不替代该项 |

以上为根代理本轮实际诊断回执。认证与channel建立后，exec/subsystem请求均没有ACK，阻断点在SSH会话请求阶段；尚不能据此认定服务端具体根因。Paramiko仅安装在任务.local，未更改全局环境、SSH认证/加密规则或远端配置。

根代理已向用户发出异步请求，请用户在目标机管理员PowerShell执行 `Restart-Service sshd` 后回报。此动作会断开现有SSH/SFTP会话，Vite、API、worker和数据库无需操作。当前等待用户执行结果，尚无服务已重启的证据，也未应用修复。

待用户回报后再重试SSH、核对实际运行源并按前述范围备份应用，最后在真实页面验收；远端恢复仍未验，不将台账或模块进度升成已恢复。若入口创建返回结果不确定，沿原项目身份核对，不连续点击创建多个项目。
