# 使用位置生产定点计划

产品最终源码为 `evidence/work-location-frozen-v2-20260921/manifest.json`。本轮已获 Root 明确发布与执行授权，并使用 Prompt 新生产归档 manifest 于 2026-09-21 13:31 UTC 完成：`evidence/work-location-production-20260921/`，6 组 / 11 图通过自审，Root 已逐张亲看正式 11 图并批准（统一记录见 docs/asset-usage-impact-root-review-20260921.md）。重跑必须使用明确批准的生产夹具与新证据目录；不能复用 native 的项目或原件 ID。

```powershell
node scripts/e2e-work-location.mjs --origin http://127.0.0.1:8089 --login .local/deployment-login.json --fixture <新的生产fixture-allow.json> --out evidence/<新的生产独立目录>
```

脚本只允许 5174 / 8089；8089 强制明确 login、fixture、out 参数且登录配置必须对应生产私有路径。不存在输出目录时才创建；不会覆盖历史证据。生产加载的真实入口与所有 split JS 响应记录 SHA，若出现 `/src/` 请求或缺少 compiled 入口 SHA 则失败。

## 夹具契约

- `passed:true`、`browserOrigin:http://127.0.0.1:8089`、实际 actor、两个专用项目、四方案 snapshots 与16条真实 impact target。所有 ID 必须来自普通生产 ZIP 导入及当前 GET 投影。
- A第二方案保留同源对象的固定旧 Take 片段、第二个 locked audio 轨片段，Board第二位置 x >700。B使用独立 Asset身份；两项目允许均 archived，脚本依据实际 status 断言归档文案，不假设 unknown 提示优先。
- archive后须重新 GET project/branch revisions 和 impact items。旧 target 正确应拒绝，不为旧夹具改变产品核验。

## 副作用与失败边界

身份验证之外，浏览器所有 API 非 GET 请求在发送前一律拦截。脚本不启动 provider / ASR / 模型，不执行 command，不修改服务器项目。

唯一写入是隔离 Chrome context 的本机测试种子：严格已批准 location 合同、真实 IndexedDB `orafo-command-journal-v1` v2 中明确合成的 unknown command，以及独立 editor draft / camera / context 字节。重新读取按公开 IDB schema核对字节，不导入 native TS 源码。上下文关闭后该浏览器 profile销毁，不清理用户真实本地数据。

成功与失败均保存请求、实际 bundle、结果和截图；四方案 snapshot在前后全等。Fixture 导入 / 归档由 Prompt 独立完成和留证，本只读脚本不在失败时偷偷归档或删除项目。

native兼容验证已完成 `work-location-native-compiled-compatible-20260921` 六组PASS。独立生产验证为 `work-location-production-20260921`：81 个浏览器 API 请求全 GET，0 `/src/` 请求，四方案完整快照不变；入口 `index-9rK20JQC.js` 的实际 SHA 为 `87394795a3a1f78e88437690a3c8688073ab3faf34539f38411567a7a843ddd3`。生产结果不替代 native / 隔离测试中对 viewer、异步竞态、普通编辑的更广覆盖。
