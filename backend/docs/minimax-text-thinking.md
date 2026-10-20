# MiniMax-M3 的显式思考配置

`ORAFO_TEXT_THINKING` 是后端文字适配器配置。默认空值完全保留原请求和方法依赖摘要；不依据输出长度、失败次数或 token 预算自动切换。

| 配置 | 模型要求 | 发送的附加字段 |
|---|---|---|
| 未设置或空字符串 | 保留原文字模型支持范围 | 不发送 `thinking` |
| `adaptive` | `ORAFO_TEXT_MODEL` 精确为 `MiniMax-M3` | `"thinking":{"type":"adaptive"}` |
| `disabled` | `ORAFO_TEXT_MODEL` 精确为 `MiniMax-M3` | `"thinking":{"type":"disabled"}` |

值区分大小写，不修剪空白。其他非空值、模型别名、M3.1、M2 或其他模型组合在派发前返回 `TEXT_THINKING_INVALID`，确定性为 `not_dispatched`，不自动重试。此切片有意只实现 MiniMax-M3，未将别的模型的不同规则隐式套用。

## 配置、权限和方法原件

- API 与实际派发 worker 应使用同一配置，随后通过现有产品流程核对方法依赖。非空模式进入文字适配器 configuration digest；旧安装/任务仍持有原依赖，不能在原任务中悄悄替换配置。依赖变更必须由原检查流程发现和确认。
- 图片适配器、图片依赖摘要和图片请求不受此文字配置影响。
- capability 仍使用既有 `available/reason`：合法显式模式可在说明中看到；非法组合不可用。它不声明已做真实模型验收，不暴露端点或密钥，不新增前端可自由覆盖的请求参数或 provider 授权。
- 空配置不会增加请求字段、改变既有 adapter identity 字符串或更改 capability 内容。`ORAFO_TEXT_TOKEN_PARAMETER` 的原行为保留，既不提高 token 上限，也不修改模型名称。

## 输出与恢复

输出预算包括模型思考消耗。预算过低可能得到 `finish_reason=length` 且没有完整正文。显式关闭思考不保证某次输出一定完整，也不是提高预算的授权。

`OUTPUT_INCOMPLETE` 仍为不完整结果；原部分正文、原 request ID、finish reason 与报告的 usage 留在回执中，不能截断/拼凑成成功候选。连接中断仍为未知结果，只沿原恢复流程查询；此配置不增加重发。

## 官方依据与本次验证

[MiniMax OpenAI-compatible API 官方文档](https://platform.minimax.io/docs/api-reference/text-openai-api)，2026-10-05 读取：M3 支持两种 thinking.type；M3.1 不允许 disabled，M2 禁用会被忽略；输出长度预算包含思考内容。本实现对非精确 M3 一律拒绝显式模式，避免静默忽略。

本次仅本机 mock HTTP：实际收到的 JSON 校验空值字节不变、两种模式、两种 token 字段、非法组合零派发、依赖摘要变化、原成功/截断/未知回执与单次请求。没有真实供应商调用或运行时部署。
