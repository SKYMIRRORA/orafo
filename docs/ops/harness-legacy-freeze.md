# Harness legacy 冻结（HA-02）

## 冻结范围

下列文件为 **legacy / 兼容只读路径**，禁止扩大产品调用面：

- `backend/internal/harness/method_install_legacy.go`
- `backend/internal/harness/node_conversation_legacy.go`

## 规则

1. 新功能不得新增对 legacy HTTP/导入入口的依赖。
2. OpenAPI 可继续描述 legacy DTO（只读兼容），但不得把 legacy 标成默认路径。
3. 守卫：`TestHarnessLegacySurfaceFrozen` 锁定上述文件名与「不得从非测试生产入口扩散」的注释契约；完整物理删除另排期。

审计：HA-02（2026-10-30 follow-up）。
