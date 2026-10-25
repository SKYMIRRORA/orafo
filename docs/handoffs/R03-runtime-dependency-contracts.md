# R03：Runtime依赖失败503合同补齐

2026-10-25。在独立 `unfinished-image-batch/orafo` 树从 `5722d5c7961dcde6fcbbf33b4da8937e32699ff2` 继续的窄合同提交。root正在独立合包与PG复验，本轮不修改其运行中源码、不借PG、不生成OpenAPI/TS/CLI；中央六账、.wolf和最终生成物由root统一处理。

## 范围与实际修复

root已另行修复 `harness.writeError`：依赖故障、超时或提交结果未核实返回503，避免旧客户端将原操作误判成明确拒绝。本提交只补该行为的公开合同，不改HTTP状态映射、Run、attempt、operation、费用、权限或重派规则。

合同统一入口是 `httpapi.OpenAPI()`。各Runtime模块有独立operation builder，后注册还会替换早先的响应集合，故只改Core helper不能覆盖所有方法。原 `GET /runtime/runs` 的实际合同没有503，也没有default；缺口还包括其他读写方法。

- 所有注册结束后运行 `completeRuntimeDependencyErrorResponses`，仅处理 `/runtime/` 下八种实际HTTP方法，跳过path parameters、summary、servers和扩展字段。不扩大到非Runtime API。
- 缺失503时补充结构化 `RuntimeCoreError`，保内层nested HarnessError和外层平台Error两种真实envelope。已有503的JSON schema、其他media、example、header、extension和原模块描述均保留；仅缺JSON media时追加，不替换原schema。
- 每个503追加一次 `RUNTIME_UNAVAILABLE` 说明：依赖不可用或原结果未核实不证明写入被拒绝/从未发生；保原操作身份查询原记录，不自动提交或派发。重复组合保持幂等，不覆盖成功状态、其他错误状态或已有default。
- 修改涉及的map逐层复制，避免模块复用同一path/operation/response/media map时把非Runtime合同一起改掉。没有复制或改写内部schema。
- Core400描述删去旧 `database error` 归类，保原输入/控制/来源/配置校验说明。

## 验证与原始失败

全部为纯Go合同/handler测试和仅编译，无PG、API/worker持久启动、供应商或模型调用。

```powershell
go -C backend test -p 1 ./internal/httpapi -run '^TestRuntimeDependencyOpenAPI|^TestRuntimeCoreOpenAPICompleteRoutesAndClosedReferences$|^TestRuntimeCoreErrorContractMatchesOuterAuthenticationAndCSRF$|^TestRuntimeRunPaginationOpenAPIPreservesOriginalCreate$|^TestImageBatchOpenAPIKeepsAdmissionAndRecoveryBoundaries$|^TestCompleteOpenAPIRegisteredRouteParity$' -count=1
go -C backend test -p 1 ./cmd/api ./cmd/contracts -run '^$' -count=1
```

- `.local/runtime-dependency-contracts/get-runs-red.jsonl`：先对真实 `OpenAPI()` 加用例，实际因GET/runs缺503失败。
- `first-composition.jsonl`：第一版直接修改map时，共用原map的非Runtime路径被改，八HTTP方法的边界反例真实失败；改为仅复制修改层后全部转绿。原日志保留。
- 最终 `final-contracts.jsonl` **8顶层+8子例全部通过，0fail/0skip**，其中新增3顶层+8子例。实际检查本子树167个Runtime operation，每个都有结构化503并接受共同 `RUNTIME_UNAVAILABLE` envelope。已有状态/503 schema/示例/响应头/media、非Runtime共享map隔离、八HTTP方法及幂等均核对。
- 本子树真实注册合同 **796 registered / 796 documented**。它不含root另外合入的DOCX路径，不能冒充root的新797合同回执；root集成后按最终源码另验。
- `commands-compile.jsonl`：api、contracts两个命令只编译通过，未执行contracts生成程序。PG55440继续归root，本轮没有访问数据库。

## 交付边界

本提交仅相关源码、测试和本交接。未更新现有生成物，故生成漂移检查需由root先统一重生后执行；不能将子树旧文件与新source的预期差异放宽为通过。`harness.writeError`实现、旧客户端原ID保留回归及root综合PG回执属于root独立提交，不并入本轮8/8计数。没有共享部署或付费验收声明。

实际提交SHA及暂存diff/data-home/提交hook回执由本轮交付消息提供，root按该独立SHA集成。
