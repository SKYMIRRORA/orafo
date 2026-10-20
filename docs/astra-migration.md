# GPT-6 Astra 接入

## 已实现

- 剧本节点的“生成分镜”调用 `POST /api/ai/story`，生成剧本、人物、场景与分镜。
- 节点 Agent 和技能提交调用 `POST /api/ai/node`，只改所选节点的标题和提示词。
- 模型固定为 `gpt-6-astra`，使用 Responses API。故事使用 `medium`，节点使用 `low`；不发送 sampling 参数。
- 服务端以 strict JSON Schema 请求结构化输出，再以 Zod 和关联约束检查结果。应用生成新 ID 与不重叠位置，保留已有图片、位置和元数据。
- 每个节点保存最近一次生成的模型、响应 ID、请求 ID、提示词版本、时间和 token 用量；旧版本草稿仍可读取。
- 同一节点去重，最多两个独立节点并发；故事拆解独占执行。取消、卸载、撤销、删除及相关内容修改都会使旧请求失效。失败可重试。
- 参考图支持本机上传的 JPG/PNG/WebP 和本站示例图片，最大 2 MB。AVIF 可作为画布素材，但 AI 分析前需换成上述格式。
- 图片、视频和音频生成另需媒体服务。当前按钮会明确说明未接入，不再回填示例图片并报告生成成功。

## 运行环境

### 本地

沿用仓库根目录的 `npm run dev`，前端 `localhost:5173` 将 `/api` 代理给 `127.0.0.1:8788` 的 Hono 服务。

后端启动时读取 `server/.env`，进程环境变量优先。`OPENAI_API_KEY` 仅服务端使用，由 OpenAI Developers 插件的安全流程创建并写入经用户确认的位置。不得加入 Git 或浏览器包。

`ORAFO_AI_ENABLED=false` 可立即禁用新模型请求，画布编辑与已有草稿仍可使用。密钥或开关变化后需重启后端。

本地服务绑定 loopback，AI 接口校验 Origin 和 JSON 内容类型。当前数据库是本机单用户存储，不具备多用户数据隔离。

### Sites

`web/app/api/ai/[action]/route.ts` 复用同一 AI 实现，读取 Worker 的 `OPENAI_API_KEY` 和 `ORAFO_AI_ENABLED`。只有通过 Sites 登录的用户可调用；缺少登录时界面提供“登录并继续”。网站密钥必须通过 Sites secret 配置，不能放进 `.openai/hosting.json`。

Sites 的 AI 路由可独立运行。现有 Hono/SQLite 的项目同步服务需要独立部署及同源代理；Vite 的开发代理不会出现在生产构建里。未配置该服务时，现有前端保留浏览器草稿模式。

## 限制与成本控制

- 每个运行实例每用户 10 次/分钟、2 个并发任务；实例总并发 8。守卫是内存状态，不是跨实例计费额度；正式运行还应使用 OpenAI 项目支出限额。
- 上游超时 120 秒，故事最多 16,000 输出 token，节点最多 4,000。取消会尝试中断上游请求，已发生的模型用量仍可能计费。
- 本版不启用异步工具调用、WebSocket steering 或多代理编排。先以同步 Responses 请求完成可验证的编辑契约。
- 使用 `store: false`；应用日志不写密钥、参考图或完整创作请求。`store: false` 不等于平台承诺零数据保留。

## 验证

```sh
npm run typecheck
npm test
npm run build
node server/scripts/eval-astra.mjs
```

最后一条仅列出 20 个评测案例，不调用模型。配置密钥后，可显式运行 `node server/scripts/eval-astra.mjs --live`，这会发起真实付费请求并将报告保存到被忽略的 `server/data/astra-evals/`。

自动测试覆盖协议、结构校验、旧草稿兼容、取消和重试身份、输入指纹、合并及错误处理。真实评测还需人工检查人物一致性、可拍摄性、中文表达和指令遵循，记录 P95 延迟及每次成功任务的实际用量。没有密钥时不能把模拟接口测试视作真实模型质量验证。

## 发布与回退

1. 在现有 Sites 项目配置密钥并验证账户能访问 `gpt-6-astra`。
2. 验证少量真实故事和节点请求，再完成代表案例评测。
3. 保存通过构建和检查的版本，先按既有权限小范围启用。
4. 出现质量或费用异常时将 `ORAFO_AI_ENABLED` 设为 `false` 并重启/重新部署；需要回退代码时恢复上一已验证版本。保留浏览器 JSON 草稿备份。

## 官方依据

核对日期为 2026-09-15。

- [Astra 迁移指南](https://developers.openai.com/api/docs/guides/latest-model#migration-quickstart)
- [Astra 模型能力](https://developers.openai.com/api/docs/models/gpt-6-astra)
- [Structured Outputs](https://developers.openai.com/api/docs/guides/structured-outputs)
