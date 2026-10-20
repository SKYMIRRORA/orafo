# 环境诊断

在 `rebuild` 目录运行：

```powershell
node scripts/doctor.mjs --profile compose --root .
node scripts/doctor.mjs --profile native --root . --json
```

诊断会读取所选配置和实际 Compose 端口，分别显示编辑与媒体制作依赖是否就绪。需要选择配置文件时使用 `--env-file`，选择 Compose 项目时使用 `--project`。`--json` 输出到终端，可由调用者保存。

检查范围包括 API 身份、Studio 页面、应用数据库认证、Temporal 服务与 namespace、对象存储签名 HEAD，以及 API/worker 的 FFmpeg 和 ffprobe。供应商只检查配置字段完整性，不调用模型、不验证额度；模型未配置不会阻止普通编辑。

| 退出码 | 含义 |
| --- | --- |
| 0 | 必要诊断通过 |
| 1 | 编辑依赖失败 |
| 2 | 配置无效或必要诊断尚未完成 |
| 3 | 编辑依赖通过，媒体制作依赖失败 |

`ready: null` 表示尚未验证。只读诊断不会自动启动服务、迁移数据库、创建存储桶、安装依赖或修改配置。Compose 内部探测需要本机已有 `node:24.16.0-bookworm-slim` 镜像；缺少时报告未验证，不自动下载。临时诊断容器仅接入所选服务网络，并在结束后核对身份再清理。

S3 HEAD 通过不代表拥有写权限；进程运行不代表所有任务队列已有有效 worker；供应商字段齐全不代表凭据有效。跨平台全新安装、写权限和真实制作链路需要分别验收。

本批已在当前 Compose 环境实测数据库、API、Studio、Temporal、S3 HEAD 和媒体工具，40 项自动测试通过。证据位于 `evidence/doctor-20260928/final-v2/`，推广记录位于 `evidence/doctor-20260928/promotion-v2/`。这只完成环境诊断子项，不代表整项部署与跨平台验收完成。
