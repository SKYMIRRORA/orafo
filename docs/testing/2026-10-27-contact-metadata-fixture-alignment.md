# 后到联系登录主线：用户管理 App 夹具回归

本轮归 R-1021-09 / R-1024-03 的代码与契约验收收口；R-1026-09 是被测后到功能，不新增功能号。

本轮固定输入为 `10ce0e3281ac1926afb26fa3a8f73fc8478ff189`，在独立 QA 工作树进行。生产代码、权限、API 合同、超时、重试和原验收断言均未修改；唯一执行性改动是 `e2e/help-test-fixtures.ts` 补两条精确 GET 响应。

## 官方失败证据与原因

[Source CI 40454348988 / job 122025604028](https://github.com/SKYMIRRORA/orafo/actions/runs/40454348988/job/122025604028) 的 Linux 用户管理生产 App 步骤 11/11 失败。原日志 4636–4658 行首次失败位于 `user-management.spec.ts:78`：成员角色、邀请、密钥单次明文、本人密钥停用及仅两次预期 POST 已检查完成，随后 `expect(f.ledger.unhandled).toEqual([])` 收到：

```text
/api/v1/auth/contacts
/api/v1/auth/methods
/api/v1/auth/contacts
/api/v1/auth/methods
```

全部 11 个失败位置都是同一严格 unknown URL 检查，唯一 URL 集合就是这两条；各出现两次来自原安全 GET 重试。后到主线的 AccountCenter 新接入 LoginContactsPanel，每次读取本人联系信息与公开登录方式，而共享帮助/管理夹具未同步。它不是成员权限、CAS、secret 或原 ID 恢复失败，也不是 Linux 浏览器安装问题：该步骤只在 Linux 执行，Windows 的成功结果不包含这 11 例。

官方原日志 398899 bytes，SHA256 `7f1a7b34d7778de664aeb182d111b91ea7be6f85996437acb50505f6fb737267`，保于本机 `.local/ci-audit/job-122025604028.log`。该官方运行 artifacts 为 0，无法下载原 PNG/DOM；本轮未声称检查过它们。

## 最窄修复

在共享夹具原有 GET 响应表中精确补充：

```ts
'/api/v1/auth/methods': { password: true, email: false, phone: false },
'/api/v1/auth/contacts': { items: [] },
```

形状依据 `web/lib/orafo/contact-auth.ts` 的 PublicLoginMethods / LoginContact 合同及原默认双关闭状态。保留密码登录，夹具账号没有绑定联系信息，不启用验证码渠道，不提供验证码、绑定、解除或管理配置的写夹具。原非 GET 拒绝规则、未知 URL 记录/阻断、权限、原请求恢复和所有严格断言保持。

## 同一生产包的红到绿

先实际构建一次普通生产 App：

```text
npm run build -w orafo-web -- --outDir C:/Users/qianye/.codex/worktrees/code-document-alignment-qa-20261026/orafo/.local/user-management-contact-ci/app-dist
```

完整 tsc 与 Vite 8.3.5 构建通过，2832 模块；保留既有 chunk 大小和 novel 静态/动态混用导入警告。未重构建生产包来取得红绿差异。

| 验证 | 实际结果 |
| --- | --- |
| 原 HEAD 夹具 + 该生产包 | 11 FAIL / 0 PASS / SKIP，34.95 秒；全部仅在 unknown ledger 发现上述两 URL，复现官方原因。运行器保存原/修字节，在 finally 精确恢复候选，恢复核验为 true。 |
| 修复夹具 + 同包用户管理 | 11 PASS，22.76 秒，0 FAIL / SKIP / RETRY。保三宽、角色/CAS、本人 key、单次明文、丢响应沿原 ID、关闭重开/换账号/失权等全部原断言。 |
| 修复夹具 + 同包写作 | 9 PASS，22.50 秒，0 FAIL / SKIP / RETRY。 |
| 修复夹具 + 同包消息 | 14 PASS，15.11 秒，0 FAIL / SKIP / RETRY。 |

合计 34 个普通 App 用例通过，全部使用同一份 dist。写作与消息使用独立进程/证据目录并行，均无共享 API。这里的写作执行、消息和管理写入由隔离 HTTP 夹具处理，不当作本轮真实 PG、供应商、商业质量或共享部署验证。原管理断言继续要求 0 unknown URL / pageerror；没有删掉新接口、放宽断言或缩减用例。

本机是 Windows / Edge；Linux 修复后的 Source CI 仍需在实际交付提交上运行并回读。本轮原 Linux 失败与本机绿分开记，不能用此前固定版本或 Windows job 的 success 代替。

## 输入、产物与隔离边界

- 根/web/CLI 依赖来自已验证同锁依赖的本树自有逐包 junction、`.bin` 与 workspace alias，缓存留本树；package-lock canonical blob `f2636d5ce81a2c1f855ecdc3bf248440454079cf`。Node 22.22.2、Vite 8.3.5、web Zod 4.6.7；没有安装或修改其他工作树依赖。
- 工作区相对 HEAD 的业务源差分为 0；修复夹具工作字节 SHA256 `3b3e76149f9cfe7f12feaa529801ec43d758103aa14a45b20246275938065d00`，canonical blob `57ee5e51fa60e0e7227fb481e9220d86eeb11c7a`，原 HEAD blob `0c1671c8fe7c3fadf782fbf274576e0223f5ab83`。
- 同包 `index.html` SHA256 `3593c5f3b66d8018cc4af6655bba578aa82c9209d2c17e1aaf78a167ea464872`。按相对文件名 ASCII 排序的文件/SHA256 数组 JSON 摘要 `fed8d4f09d6c4d696f71ef0670dd4e4bd794c0c79a983019efa965f6e9930ff6`；完整清单见本机 `proof.json`。
- 显式 `ORAFO_DEV_AUTO_LOGIN=false`、`ORAFO_CLI_LIVE=0`、`NOVEL_LOCAL_CONTRACT=0`、`ORAFO_TRACE_HTTP_REAL=0`；preview 不加载环境文件，API fallback 为 `127.0.0.1:1`。独占 5399 / 5331 / 5397，`reuseExistingServer=false`，退出后均无监听；未动 D 冻结树、用户 WIP、原服务或数据库。
- 原日志中的 `/__orafo/frontend-delivery` 代理到 dead fallback 会记录 ECONNREFUSED，未伪称控制台全无诊断；它不在该 API ledger 失败集合，也未增加线上访问或写入。

本机证据统一保于 `.local/user-management-contact-ci/`：`build.log`、`baseline.log` / `baseline/results.json`、`baseline-summary.json`、`baseline-receipt.json`、`green.log` / `green/results.json`、`writing.log` / `writing/results.json`、`messages.log` / `messages/results.json`、`proof.json`。测试痕迹、截图、原码与候选字节副本及 dist 不提交，本文保留跨电脑可复核的输入、计数、命令和摘要。
