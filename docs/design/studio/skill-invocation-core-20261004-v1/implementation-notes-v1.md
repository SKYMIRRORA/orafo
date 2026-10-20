# G01 执行内核的最终接口说明

本文补充已批准的 contract-v1，不修改原图或原合同。此切片只建立可复用的多阶段内核，不宣称三个领域方法、方法编辑 UI 或整品完成。

- 数值槽沿已有 Binding 的正式名称 `number-with-unit`，而非合同示意中的 `number`。当前支持 text、enum、number-with-unit、boolean；实际校验仍由已有 ValidateBinding 负责。
- 原操作者 GET Invocation 时，`admission` 是完整原语义回执。其他仍有项目只读权限的协作者可读阶段/结果投影，`admission` 明确为 null；独立 admission/input GET 仍只允许原 actor，越界返回 404，不是 not_found。
- 受理与阶段输入均保持 canonicalRequest 原始 Go JSON 字节及其 SHA256。此专用 typed 响应没有供应商私有任务字段，不通过通用 Run 的任意字段名删减器；合法用户槽名不会被改写。
- 阶段输入 received 不等于 applied。执行时再次核对完整原 stage/task/run/generation/revision。已确认阶段不受排队的后续输入、重复完成通知、晚到失败通知覆盖。
- 暂停/继续使用同一 Run 和原 operation。明确 unknown_outcome/accepted_pending 阻止重做和继续派发；工作进程中断的 dispatching 原操作只由已有尝试恢复逻辑核对，不创建新代次。继续不代表服务配置已经可用，实际派发仍核固定安装、原方法与配置。
- 每阶段仅一份真实候选，文字读取实际 Asset 字节并核 SHA/大小/UTF-8，图片读取真实字节并核 SHA/大小和可解码尺寸。技术检查不声称审美质量或语义正确性。只有人工确认的候选进入结果包；不自动采用 Take。
- 对新 Invocation profile 加入旧 Production 入口身份占用守卫、专用输入和异步幂等守卫。普通非绑定 Production 和旧单候选方法保留既有行为；旧内置 Skill 的 execution 缺省不序列化。
- 新迁移 052；不包含 B 的 053 Memory 范围扩展。Invocation 明确只使用显式输入、冻结 Brief/目标和已接受的阶段产物，不读取隐式 recent memory。
- 所有新增验证仅使用独立 PostgreSQL/Temporal 与本机 httptest 合成模型端点，真实供应商调用为 0；没有升级服务或正式部署。
