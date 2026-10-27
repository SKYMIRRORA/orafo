# 帮助正文与 Apifox 维护

对应需求 R-1023-11。站内帮助与 Apifox 共用 `articles/` 中的十四篇 Markdown。`catalog.json` 负责标题、分类、摘要、搜索词与相关文章，`apifox.json` 只保存已经发布的实际公开链接。

用户已确认目前没有 Apifox 项目。默认配置为空，站内正文可以阅读；没有创建项目、上传文章、发布文档站或启用后台同步。

## 内容目录

| ID | 帮助文章 | 分类 |
| --- | --- | --- |
| getting-started | [开始你的第一次创作](articles/getting-started.md) | 开始创作 |
| canvas | [在画布里制作图片、声音和视频](articles/canvas.md) | 画布与素材 |
| scripts-and-skills | [写剧本、改编小说与使用创作技能](articles/scripts-and-skills.md) | 剧本与技能 |
| assets-and-references | [上传素材、查找原件与设置参考](articles/assets-and-references.md) | 画布与素材 |
| projects-and-reopen | [保存、归档与完整工程回开](articles/projects-and-reopen.md) | 工程与记录 |
| history-and-sharing | [查看创作记录与分享作品](articles/history-and-sharing.md) | 工程与记录 |
| account-and-billing | [账号、工作室与积分](articles/account-and-billing.md) | 账号与恢复 |
| recovery | [失败、断线和结果待核对怎么办](articles/recovery.md) | 账号与恢复 |
| editing-and-delivery | [时间线剪辑、字幕与成片导出](articles/editing-and-delivery.md) | 导演与剪辑 |
| messages-and-notifications | [查看消息与创作通知](articles/messages-and-notifications.md) | 账号与恢复 |
| preferences-and-shortcuts | [设置偏好与使用快捷键](articles/preferences-and-shortcuts.md) | 账号与恢复 |
| tools-and-plugins | [使用工具与查看插件连接](articles/tools-and-plugins.md) | 工具与探索 |
| director-3d | [用 3D 导演台安排站位与机位](articles/director-3d.md) | 导演与剪辑 |
| knowledge-and-inspiration | [使用创作知识库与灵感广场](articles/knowledge-and-inspiration.md) | 工具与探索 |

2026-10-24 内容修订对照本机已部署的复合前端冻结源码，并抽查本机可见入口；这是历史基线。2026-10-26 在主线 `6dbd3854` 另核六页实际入口与权限，补充个人中心、工作室设置、存储空间和知识模型许可的区别；现行增量与验证范围见 [功能对照](coverage.md)。[机器可读对照表](function-map.json)保留原批次功能、源码行号和验证范围，不冒充本轮逐条全量重验。每篇覆盖对应入口、准备条件、操作步骤、结果和常见问题。维护对照不属于普通帮助导出。源码核对、只读页面核对和真实业务执行分别记录，不以文章数量代替生成、采用、支付或恢复专项通过。没有固定记录价格、模型可用性或账号额度；这些值以运行页面为准。普通帮助可以说明开发者入口及其授权边界，不包含私有接口参数、真实工程正文或凭据。

`e1145cec` 后到主线的用户管理、本人密钥原请求恢复与消息本机编辑增量，已按实际源码补入账号、消息和素材文章；细目见 [后到主线覆盖](coverage.md)。原用户管理专项回执仍沿 R-1026-08 固定交接，本次帮助核对不替代其真实业务或新主线整包验收。

## 站内功能入口链接

正文中的 `#orafo-open/{固定 ID}` 是 ORAFO 站内受控动作。只有 `actions.json` 登记的入口可以被站内帮助接收，用于打开对应页面、表单、详情或面板。链接不执行生成、保存、采用、创建工程、发布、支付等操作，也不接受任意路由或工程标识。

工程入口的文字注明「当前工程」。没有当前工程时，先选择已有工程，不自动选列表首项或新建。新建入口只打开保留原填写内容的表单，三项技能入口只打开详情。功能打开后可「返回帮助」回到原文章，也可「返回原创作」回到来源页面并保留未发送内容。

帮助往返保留来源实例；R-1025-02另为实际接入的创作编辑区提供同浏览器、同站点地址的本机草稿与位置恢复。正文要区分本机副本、已保存工程和运行中的原任务，准确写出保存成功、冲突副本、存储失败及附件缺失的处理；不把草稿恢复写成自动发送、重新生成、保存成功或跨设备同步。范围和验收证据见功能对照，旧帮助往返验收不替代刷新或关闭重开验证。

普通 Markdown 导出仍逐字节复制同一份源正文，保留可读的入口文字、菜单路径与 `#orafo-open/` 链接，不转换或另存第二份全文。Apifox 中的这些片段链接不是外站可执行的 ORAFO 入口；读者仍可按正文路径操作，或回到 ORAFO 的站内帮助点击。导入后的链接表现需要在 Apifox 预览核对，不把外站片段跳转当作功能已打开。

## 生成可导入包

在仓库根目录运行。

```powershell
npm run help:apifox:check
npm run help:apifox:export
```

默认输出在 `.local/apifox-help/`，不进入 Git。

- `articles/` 是准备批量导入的普通帮助 Markdown。
- `manifest.json` 保存 ID、标题、摘要、来源文件与 SHA-256，用于核对导入范围，不是 Apifox 项目备份格式。
- `README.md` 说明导入和链接回填步骤。

需要另备内部接口资料时才运行下列命令。完整 OpenAPI 会放在独立的 `internal-api/`，不要和普通帮助一起发布。

```powershell
npm run help:apifox:export -- --include-internal-api
```

`--out-dir` 可指定新的导出目录。脚本不删除既有目录；如果其中有已从目录移除的旧文章，会停止并要求使用新的空目录。重复导出普通帮助不会删除以前显式导出的内部 API 目录，导入时始终只选择 `articles/`。

## 在 Apifox 中设置

1. 创建项目，为普通帮助建立专门目录。使用「导入数据」的 Markdown 导入，批量选择导出包 `articles/` 内的 `.md` 文件。Apifox 每个文件生成一篇说明文档。[官方 Markdown 导入说明](https://docs.apifox.com/import-markdown)
2. 按上表分类整理目录，核对标题、列表、表格与正文末尾。逐篇确认内容，避免导入旧包或包含内部资料。
3. 配置「发布文档站」，选择普通帮助目录及访问范围，预览后发布。长期入口使用文档站地址；快捷分享适合临时交流。[发布文档站](https://docs.apifox.com/publish-documentation-site)
4. 如需导入内部 OpenAPI，使用独立内部项目或内部目录，并先核对资源可见性与文档站发布范围。Apifox 资源默认可见性不可代替本项目的开发者鉴权。[资源可见性](https://docs.apifox.com/documentation-visibility-settings)、[OpenAPI 导入](https://docs.apifox.com/doc-5174534)
5. 发布后复制文档站根地址与每篇文章的实际永久链接，按下一节回填。不要根据文章标题拼接或猜测文档路径。

仅配置链接不会使 Apifox 与仓库自动同步，也不会改变 ORAFO 角色、生成费用、采用或原任务恢复权限。

## 回填真实链接

编辑 `docs/help/apifox.json`。`siteUrl` 放文档站首页；`articles` 的键使用上表固定 ID，值放对应文章的实际链接。没发布的文章可以不填，不用首页充当对应文档。

```json
{
  "siteUrl": "https://你的实际文档站地址",
  "articles": {
    "getting-started": "https://你的实际文档站地址/该文档的实际永久路径"
  }
}
```

示例仅表示结构，不是可用站点。配置只接受不带账号密码的 HTTPS 地址；令牌、密钥或登录参数不得放进 URL、前端或 Git。改完运行检查，再按正常流程构建和部署前端。

逐篇链接在新标签打开，保留当前创作页面。未配置的文章仍使用站内正文，不显示伪造的线上文档链接。线上站点不可访问时，可以关闭该标签继续阅读站内说明。

## 日常更新

修改功能时先核对当前源码、实际按钮和停止条件，再更新对应 Markdown；增加文章时同时更新目录、关键词和相关文章。站内渲染与导出都读取同一份正文，不维护第二份手写全文。

重新检查、导出并在 Apifox 更新对应原文档，保留文档 ID 与永久链接；如果链接改变，回填配置后重建前端。导入后再预览线上版式，不能把本地检查通过视为 Apifox 已同步。

自动同步未配置。Apifox 的定时导入在普通客户端模式下依赖客户端运行；持续后台同步需要另行部署 Runner，不能只创建一个定时配置就宣称自动更新。[定时导入说明](https://docs.apifox.com/scheduled-import)
