# Docker 本地部署更新与生产基础验收

当前启动入口是 [deploy/README.md](../../deploy/README.md)。本机只用 `deploy/compose.dev.yaml` 起 PostgreSQL 和 Temporal，API 与网页在宿主运行。下文是 2026-09 的历史验收；其中的 `deploy/compose.yaml`、后端镜像和网页镜像不在当前目录，不能当作现在的部署步骤。



入口为 **http://127.0.0.1:8089**。各次发布使用已有私有配置更新 `orafo-studio` Compose 项目，保留 PostgreSQL、媒体缓存、SeaweedFS 持久数据。下文按时间区分冻结版本，旧记录不代表最新镜像。

**当前登记发布：2026-09-21 15:19:44（UTC+8），首帧弹窗布局前端热修。** [发布记录](../evidence/production-release-reference-dialog-20260921/README.md)记录前端 `4baeaf93…67646`、入口 `index-C50C3vRj.js`；API/worker保持15:03的`0923aace…c68a76`。仅修改弹窗尺寸与网格约束；1440/390首帧和人物参考4入口6状态生产复验通过，真实GET404/归档禁写保留，Root已亲看首帧四图。其余五服务进程未重启、31迁移不变、原3作品22原件和配置/挂载保持。旧页面不中断、新离线壳通过；0模型。方法安装及素材集合新管理仍在后续开发。
**前次部署：2026-09-21 15:03:02（UTC+8），归档写入保护与制作回执修复。** [发布记录](../evidence/production-release-archive-guards-20260921/README.md)记录 API/worker `0923aace…c68a76`、前端 `b8dafdaa…a219`、入口 `index-BkLj_eru.js`，数据库仍31个迁移文件。事务内方法/记忆/旧Prompt归档守卫、只读页面与媒体GET-only核验已上线；冻结后端13顶层/25含子项测试、生产方法5组和媒体5组功能验收通过。首帧弹窗桌面裁切另修，不记视觉通过。3数据库/276素材/229不同原件/473文件备份，原有3作品22原件、挂载/配置保持；本轮0模型。完整产品仍在开发。
**前次部署：2026-09-21 14:31:55（UTC+8），仅更新前端检查器连续编辑与归档只读。** [本次发布](../evidence/production-release-inspector-editing-20260921-v2/README.md)记录前端 `3fb09616…aa693`、入口 `index-t9or4AVd.js`；API/worker 保持 13:58 的 `e576d017…954b`，31 个迁移文件不变。真实生产连续保存、延迟回包后新输入、远端同字段 409、390px/24px 字号和归档选择全文回归通过，原有3作品22原件保留。只重建 studio，另五个服务的进程保留；旧页面不中断及新离线壳通过，跨版本存储仅合成探针与空 journal。本次未新增模型调用或重跑全套测试。
**前次部署：2026-09-21 13:58（UTC+8），035/036已执行，实际共31个迁移文件。** [素材整理、目录导入与Prompt实验发布](../evidence/production-release-asset-experiments-20260921/README.md)记录API/worker `e576d017…954b`、最终前端`957ddf3a…1833`。3数据库/256素材登记/227不同对象/469核验文件一致备份，原有3作品22原件、6服务挂载/私有配置保持；live/ready200。素材整理/409冲突/手机回执、4文件导入/极端basename、关系标签独立层与AI02生产无模型调用定点分别通过。

发布前前端13文件77测试与typecheck通过；v22后端完整运行仍如实保留309通过、1个OpenAPI失败、6跳过。重新生成后，冻结v23定点10条通过、0测试跳过，包括OpenAPI确定性；不能称v23完整套件全绿。旧页面跨切换超过3分钟不重载、新离线壳通过，但仅合成localStorage探针与空命令journal，未证明真正非空编辑器草稿升级。后续Workbench Inspector调整不属于13:58镜像，已在上文14:31独立发布；完整产品、全设备和性能资格继续未完成。

**前次部署：2026-09-21 11:04（UTC+8）API/worker更新到033/034，前端加入实体资料、提示词作者页和画布关系查看。** [该次增量发布](../evidence/production-release-entity-prompt-20260921/README.md)保留不可变构建、3数据库/253条素材备份、原有3项目22份原件保留、6服务挂载/私有配置保留、旧页面持续操作及新离线壳验证。其专项与性能证据按各自版本独立解读。

**前次部署：2026-09-16 20:55（UTC+8）API/worker更新到032，23:27前端加入大纲虚拟列表与手机定位。** [最新画布发布](../evidence/production-release-2026-09-16-canvas-performance/outline/README.md)含源码/资源版本、真实回执与离线升级证据；千对象探索复测选中 p95 24.0 ms、首次可操作 1474.7 ms，全部关系平移 49.9 ms 仍超标，受控资源验收未完成。节点更新、历史事件去重与拖动失败恢复见 [22:50 发布](../evidence/production-release-2026-09-16-canvas-performance/README.md)。品牌母版、作品集合、项目生命周期、发音词典与独立草稿，以及21:21声音原件补发见 [工作区制作增量发布](../evidence/production-release-2026-09-16-workspace/README.md)。逐句配音、文字剪辑、脚本原件、扩展交付和字幕排版的16:00发布证据见 [前次制作增量](../evidence/production-release-2026-09-16-caption/README.md)。下文20:55、20:44、18:20等时间均为2026-09-15的历史验证，不代表最新镜像。完整产品仍在开发；没有以增量发布代替全量完成。

## 更新内容

按 `deploy/.env` 和 `deploy/compose.yaml` 构建最新 API、worker、前端；Linux 构建内执行 Go 编译及前端 `tsc --noEmit`、Vite production build。API/worker 镜像生成于 18:16，前端及代理最终镜像生成于 18:20（UTC+8）。精确镜像 ID 与时间见验收目录中的 `images.json`，后续源码修改不会自动改变这些镜像。

升级前发现生产 nginx 对 API 和 health 返回 502，同一 nginx 容器内按 `api` 服务名直接请求却成功。此次将代理改为 Docker DNS 动态解析的 upstream，避免长期保留旧 API 地址。配置使用共享 zone 和 `server ... resolve`，与 [nginx 官方 upstream 说明](https://nginx.org/en/docs/http/ngx_http_upstream_module.html#server)一致。

通过真实网络切换验证：保持 API 和 nginx 容器进程不变，将 API 从 `172.21.0.5` 改为未占用的 `.250`，就绪入口约 7.57 秒恢复；恢复原 IP 后约 7.55 秒再次恢复。nginx 全程未重启。测试结束时已恢复原网络地址。

## 真实通过的检查

| 检查 | 结果 |
|---|---|
| 数据保留 | 升级前 4 个项目和 10 个实体身份仍存在；6 份登记素材全部重新下载并与原 SHA256 一致 |
| 配置与卷 | `deploy/.env`、S3 与 IAM 私有配置哈希未变化；三个原有持久卷保留 |
| 服务启动 | PostgreSQL healthy；API、worker、SeaweedFS、Temporal、nginx 正常运行；两个 Temporal 初始化任务退出码 0 |
| 后台队列 | worker 实际启动 `orafo-creative` 与 `orafo-media` 两条队列 |
| HTTP 与鉴权 | live/ready 返回 200，匿名读项目返回 401，已有会话缺 CSRF 写入返回 403，既有账户实际登录成功 |
| 生产资源 | 新登录页、工作台、素材库可读；哈希 JS/CSS 返回正确内容类型；首页图片完成实际解码 |
| 离线恢复 | Chrome 真断网后修改名称、刷新，IndexedDB 本机副本保留；服务器仍是原值；联网后只增加一次实体 revision |
| 窄屏 | 390×844 首页没有横向溢出 |
| 领域面板 | 对保留的导入项目只读打开成员、分支、审核、交付；没有发起邀请、审核决定、合并或渲染 |

浏览器未报告页面异常。本轮创建的三个 `[验收] 生产离线基础…` 项目都已软归档，复查数据库确认未归档数量为 0。旧项目保持原状态。

## 证据与复跑

[生产验收目录](../evidence/ui-redesign-production/README.md)包含 `results.json`、数据基线、配置保留布尔结果、镜像/容器/卷元数据、真实截图，以及 `proxy-dns-recovery.json`。

```powershell
# 在 rebuild 目录，使用现有私有配置更新；不删除任何卷
node scripts/prepare-previous-static.mjs
docker compose --env-file deploy/.env -f deploy/compose.yaml -p orafo-studio build api worker studio
docker compose --env-file deploy/.env -f deploy/compose.yaml -p orafo-studio up -d --no-build

# 已有基线时执行生产基础验收，自动软归档本次项目
node scripts/e2e-production-redesign.mjs
```

`scripts/verify-proxy-discovery.mjs` 是有短暂中断的运维测试，只有在允许短暂 API 断连的本地维护窗口执行。它针对 `orafo-studio` 网络，验证前检查目标地址未占用，并在 finally 中恢复原地址。

## 本次未覆盖

这是更新部署和基础回归，不替代完整领域验收。没有重新执行真实模型生成、完整媒体渲染、多人并发、长时间离线冲突、压力测试、灾难恢复或公网 HTTPS 配置。以前的媒体与恢复证据仍分别保留，不能当成本轮执行结果。

当前 ready 接口只报告数据库就绪；本轮 S3 的可读性由六份真实素材下载校验补充，worker 就绪由实际队列启动日志补充。仍存在前端大 chunk 构建提示。画布设计卡片的旧布局样式冲突已反馈页面所有者，本次未修改 UI 源文件，不将这轮通过称为所有页面视觉通过。

## 后续增量与示例迁入

2026-09-15 19:49（UTC+8）更新 API 与 worker，包含图片片段替换速率上限修复。原有七个项目（四个正常项目、三个此前归档的验收项目）、十三个对象、六份素材及私有配置均保留。数据库、Temporal、SeaweedFS 与原生开发进程未重建。

从原生工作室只读导出三个“示例 ·”ZIP 项目，再在 8089 导入为三个全新身份；逐项核对实体、设计图层、画布位置、采用状态、独立片段、轨道及全部素材 SHA256。重复执行沿用私有 registry 中的身份，不覆盖作品。叙事示例另完成 Linux 持久队列的 16 秒静态图片预演 MP4，全部编码帧解码和四段实际抽帧检查通过。

本轮完整版本、示例访问链接、导入和预演证据见 [增量部署与示例目录](../evidence/ui-redesign-deployment-examples/README.md)。前端最终发布时间和浏览器结果以该目录最终镜像记录及 `browser-results.json` 为准，不将原先18:20前端镜像作为后续源码的验证结果。

另将项目包导入的精确 nginx 路由上限与后端对齐为1026 MiB（1 GiB文件+2 MiB multipart体开销），普通素材保持101 MiB。完整代理头、动态Docker DNS和超时配置保留。`verify-import-proxy-boundary.mjs` 通过仅请求头的 `Expect: 100-continue` 验证上下界和路由隔离，不发送大文件；认证仍返回401给匿名导入。

### 生产缓存升级

真实旧浏览器回访曾继续读取旧首页入口。因此补充完整静态资源清单：构建固定首页、当前版和上一版 JS/CSS/字体的 SHA256；新 service worker 全部下载并校验成功后才切换独立缓存。任何一项下载或校验失败均保留旧离线页面。在线导航重新校验 HTML，但不将尚未验证的新页面覆盖到旧完整缓存。

发布不强制刷新活动页面，不清除 IndexedDB、本机命令或草稿。nginx 对首页、worker 和清单要求重新校验，对实际哈希资源长期缓存，对404不设 immutable。构建前运行 `prepare-previous-static.mjs`，保留上一代尚未访问的懒加载资源；`scripts/start.mjs` 已自动接入。服务端仅保证当前版与上一版，浏览器已经缓存的更旧资源保留，不保证未缓存的更早版本资源。停掉旧前端后再首次构建取不到上一代资源时，该保障不适用。

故障注入测试见 `service-worker-tests.txt`；真实旧profile后台接管、普通重载、离线项目深链和本机存储比对以 `shell-upgrade-results.json` 为准。没有采用强制 reload 或清除用户数据来使验收通过。

本轮后续原生 API 与 worker 也由独立维护流程最终在20:51更新，含新增输出摆放修复；原生 PostgreSQL、S3、Temporal 未重建。证据为 `evidence/native-final-update.json`。该原生更新与这里的 Docker 服务更新相互独立。
