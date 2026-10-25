# web-read-v1

R-1018-12 的公开网页读取运行时。业务 Run 绑定原作者、工作室、工程、分支、固定 URL 列表、profile digest 与 operation ID。提交前冻结允许范围；外发意图先落库，同 ID 变参冲突，未知结果只查询原操作。

生产 Broker 只接受 1–4 个明确、规范化的 HTTPS URL，443 端口；拒绝查询参数、片段、凭据、上传、DoH 端点。固定 Quad9 `9.9.9.9:853` 的 DNS-over-TLS 证书验证解析 A/AAAA，拒绝任何私网、loopback、链路本地、metadata、benchmark、IPv4-mapped/NAT64 特殊地址。随后直接拨号经过检查的 IP，以原域名验证 HTTPS；无代理、环境 Cookie 或 Authorization。每次跳转都必须仍在原明确 URL 清单，并重新解析、检查、固定 IP。没有系统 DNS/HTTP/DoH 降级。

Broker 每页最多抓取 1 MiB UTF-8 HTML，最多 5 次导航，操作最多 90 秒、4 页，最多 2 个操作并发。没有登录、表单提交、链接自动跟随、付费 API 或站外写操作。部署网络需要允许固定 DNS-over-TLS 与公网页面 HTTPS；不可达时保留原操作失败，不放宽地址策略。

冻结的 HTML 交给真实 Playwright Chromium 渲染，返回浏览器序列化 DOM、正文和 1280×800 PNG；原 HTML 与 DOM 分别保留 SHA256。页面 JavaScript 关闭，service worker/download 关闭，所有子资源请求拦截，浏览器 network none。页面中的链接要由用户作为新明确读取提交。这个版本展示静态页面快照，动态脚本、远程图片和 CSS 不会联网补齐。

浏览器子容器使用固定 image ID、uid 1000、只读根、cap-drop ALL、no-new-privileges、有限 CPU/内存/PID、仅 /tmp tmpfs，完全没有宿主目录、Docker socket、平台密钥或用户浏览器会话。Chromium 内部 sandbox 关闭，依靠外层 Docker 进程/文件系统/网络边界；**不声称是 gVisor/runsc 强隔离**。可信 Broker 需要受控 Docker socket 来创建和停止这些固定容器，必须独立部署，不能与公开任意代码执行合并权限。

构建使用 `Dockerfile.renderer` 中固定的 Playwright 基镜像 digest 与对应 playwright-core 版本。运行时 `--renderer-image` 必须是本机实际不可变 `sha256:...` image ID；profile digest 包含 image ID、网络策略与固定隔离合同，产物接收方再次独立验证身份、每跳 IP/URL、原 HTML、DOM、正文、PNG 字节 SHA 与严格 MIME。资源仅保存为 Run 资料，不建立 Take、不自动采用。原网页及所有提取文本始终是低信任来源，不能变更系统工具、代码、URL 清单或权限。

服务 `webreadd` 监听专用 8816 HTTPS，强制专用 CA 双向 TLS 和独立 bearer token。必须显式提供 `--root`、`--renderer-image`、`--token-file`、`--tls-cert`、`--tls-key`、`--client-ca`。私密配置与 journal 放在 `.local`，不入仓。`local-pki.go` 只为隔离本地验收生成七天证书，拒绝覆盖既有 token；生产应由受控证书管理配置。

测试：`go test ./internal/webread` 包含地址/SSRF/DNS pin、受控本地跳转/超限/MIME 反例、去重/取消/重启未知不重派、独立输出篡改和 HTTP 授权。显式设置 `ORAFO_WEBREAD_LIVE_TEST=1` 与 `ORAFO_WEBREAD_RENDERER_IMAGE=sha256:...` 后，真实公开页面和敌意静态 HTML 在独立 Chromium 中验 DOM/正文/截图/脚本关闭/子资源拦截；需要 Linux Docker socket。受控本地 fixture 仅 Go 单测注入 transport，生产 daemon 无对应开关或私网白名单。

业务隔离环境入口是 `scripts/execution-workbench-test-env.mjs`（冻结源码、固定 Go 镜像、二进制 SHA、专用 PostgreSQL/Temporal/8808 API/本地模型夹具）。完整链检查在 `scripts/verify-execution-workbench-chain.mjs`；真实网页与 Python 执行单独记录，模型协议夹具不代表商业模型质量、真实付费或已经超过 Manus。
