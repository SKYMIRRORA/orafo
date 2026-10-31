# AUDIT Track5 A23-N04 截取正文不称全文

| 项 | 结论 |
|---|---|
| 截取正文明示节选／预览／截取 | **FIX** |
| 截取 chrome 不得称「全文」 | **FIX**（asset-library 去掉「下载原件可查看全文」） |
| truncated 元数据 only（不凭短文本） | **FIX** |
| gateFullTextClaim 拦截全文声称 | **FIX** |
| 保留既有完整阅读路径（下载原件） | **KEEP** |
| 不新增全文接口／展开加载 | **KEEP** |
| stub chat / mock botbot messaging | PARK KEEP |
| push / PR / CloudAgent / Kane ping | 勿 |
| vitest N04 | **12 passed** |
| A23-N06 | **NOT started** |

## Tip lineage

| Tip | base / note |
|---|---|
| A24-N05 | HEAD `9676430ce` (code tip `f36a0ac8d`) static-sample-example-attrs |
| **A23-N04** | this tip — 截取正文不称全文 |

## Tip SHA

`a5ab514455bf30c353cdd525e0a4857afd4ee433` (short `a5ab51445`)
