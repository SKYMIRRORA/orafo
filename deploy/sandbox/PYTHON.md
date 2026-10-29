# 一次性离线 Python profile

R-1018-12，`python-offline-v1` 独立于现有 `media-inspect-v1`。这是冻结的CPython标准库执行，`-I -S -B /input/program.py`，固定环境、无外网、无平台凭据、无Shell/pip/site-packages/在线装包/GUI-Tk。不是持久工作区。业务请求必须先沿平台授权冻结来源，不直接给用户公开sandboxd。

## 代码与产物合同

`POST /v1/operations`沿原接口，Python额外声明`profile:"python-offline-v1"`、`program:{code,sha256}`和`outputs:[{slot,mediaType}]`。代码SHA是原文UTF-8字节摘要，上限32 KiB。输入1–16个已授权项目媒体，单个64 MiB、总256 MiB上限不变。`/input/manifest.json`为`{schemaVersion:1,files:[{assetId,sha256,mediaType,bytes,path}]}`，path依次固定`/input/asset-00`…`asset-15`。输入/脚本只读，cwd为本轮临时`/work`。

声明1–3个不重复槽，必须全部生成，不接受额外文件、任意路径或主动内容类型。

| 槽 | MIME | 固定输出 |
| --- | --- | --- |
| result-json | application/json | /output/result.json |
| result-text | text/plain | /output/result.txt |
| result-image | image/png | /output/result.png |

单产物1 MiB，总输出介质4 MiB，PNG至多4百万像素且完整解码，JSON单值无尾随，text为UTF-8且无NUL。`/output/report.json`由可信init预留，代码不能写。成功回执`Operation.Outputs`含各槽实际字节/base64与SHA；`Report`含schemaVersion/profile/codeSHA256/inputs[{assetId,sha256,mediaType,bytes}]/exitCode/stdout/stderr/stdoutDroppedBytes/stderrDroppedBytes/outputs[{slot,mediaType,bytes,sha256}]。日志每流16 KiB，超出继续排空并计截断。

可信init在guest内仅拥有SETUID/SETGID以降权，Python固定UID/GID65532且无capability；root/input只读，输出sticky tmpfs，报告root拥有。这防止脚本伪造执行报告/退出状态/日志。恶意程序仍可拒绝产出或输出无效数据，保留原操作失败，不自动换ID重跑。

资源：内存1 GiB、memory+swap总1 GiB（需实际swap.max=0）、2核配额、pids64、CPU60秒、wall120秒、/tmp64 MiB、/work256 MiB。限制须用实际越界测试验证。取消/重启复用原journal/watchdog，取消同时清新Outputs。空Profile/无Program/Outputs旧请求字节/hash、`MakeProfile`算法均保持；Python用`MakePythonProfile`及独立root/journal，两种profile不可交叉执行，缺runtime不回退宿主或runc。

## 发布与生产身份

只允许可信官方CPython依赖镜像并记录实际digest；`prepare_python_rootfs.py`只拷解释器、标准库/共享库与静态init，不拷镜像配置、home、项目、Shell、pip、site-packages或凭据。ldd会执行受信来源程序，只对可信镜像运行。

```sh
CGO_ENABLED=0 go build -trimpath -o sandboxd ./cmd/sandboxd
sandboxd --make-profile --profile-name python-offline-v1 \
  --rootfs /opt/orafo/python-rootfs --runsc /opt/orafo/runsc/runsc \
  --root /var/lib/orafo-python > python-profile.json
sandboxd --profile /etc/orafo/python-profile.json --listen 0.0.0.0:8812 \
  --token-file /etc/orafo/python-service-token \
  --tls-cert /etc/orafo/python-server.crt --tls-key /etc/orafo/python-server.key \
  --client-ca /etc/orafo/python-client-ca.crt
```

按[原部署说明](README.md)检查宿主cgroup、目录权限、启动顺序与真实隔离门禁。生产为TLS1.3+mTLS+token；服务器SAN匹配URL，Python有独立专用客户端CA/身份/root/journal。客户端用`NewPythonHTTPClient`，配置`ORAFO_PYTHON_SANDBOX_URL/TOKEN/PROFILE_DIGEST/CA_FILE/CERT_FILE/KEY_FILE`，不隐式混用媒体证书。缺配置/错摘要/不受信证书不可用，不降级公网明文。HTTP只允许显式loopback测试档。

## 本轮专用真实runsc测试

`Dockerfile.python-runner`是受信Linux launcher，外层privileged只为本轮专属namespace/mount/cgroup；它不是不可信代码的隔离层，代码仍必须在内层真实runsc。禁止挂Docker socket、宿主home、私钥或全仓.env，不注册全局runtime，不停止已有容器。

```sh
docker build -f deploy/sandbox/Dockerfile.python-runner -t orafo-sandbox-python-20261021:dev .
docker run -d --name orafo-sandbox-python-20261021 \
  --label orafo.owner=sandbox-python-20261021 --privileged --cgroupns private \
  --memory 3g --memory-swap 3g --cpus 4 --pids-limit 1024 \
  -p 127.0.0.1:8812:8812 orafo-sandbox-python-20261021:dev
node deploy/sandbox/prepare_python_container.mjs
node deploy/sandbox/verify_python_container.mjs
```

每次源码变化后用新冻结源重建/测量并启动同一版本；命令本身不是通过记录，真实结果、缺能力、skip另存证据。runsc官方release tar+SHA512校验，须保留gvisor-bin伴随文件，见[官方安装说明](https://gvisor.dev/docs/user_guide/install/)。`setup_python_test_tls.sh`只生成本轮短期合成PKI，不是生产CA/轮转验收。仅管理owner标签及核实精确ID属于本轮的资源。

## 独立业务链的复跑前置与构建

`scripts/sandbox-python-test-env.mjs`用于本轮Windows/Docker Desktop独立环境，不是生产安装器。需要已运行的本轮Python daemon、对应短期Linux mTLS配置，以及可从容器访问的Temporal `host.docker.internal:7240`。私密配置文件包含六个 `ORAFO_PYTHON_SANDBOX_*` 键，证书路径固定映射 `/python-auth/<文件名>`，URL为 `https://orafo-sandbox-python-20261021:8812`；由本机专用PKI准备，不从别的电脑复制私钥。

业务源码不再依赖另一代理未入库的 `.local/sandbox-python-backend-20261021`。显式提供一个**已核对且含迁移095的干净冻结backend目录**，再构建到全新版本目录。若从Git取源，须先由原负责人解决现有合并并提交本批源码，再对包含本批源码的明确commit使用 `git archive`，不要把当前旧HEAD当成新实现。以下在仓库根目录执行，两个路径换成本机实际冻结目录和一个尚不存在的输出目录：

```powershell
$env:ORAFO_PYTHON_TEST_FROZEN_BACKEND = 'D:\orafo-frozen-input\backend'
$env:ORAFO_PYTHON_TEST_BIN_DIR = 'D:\orafo-test-output\python-api-worker-v1'
node scripts/sandbox-python-test-env.mjs --build-services
```

构建命令只在固定digest的官方Go容器内运行 `CGO_ENABLED=0 go build -mod=readonly -trimpath`，源码只读，输出写新目录；不覆盖当前bin、不启动业务服务。`build-receipt.json`记录源文件和两个二进制SHA。构建前后源摘要必须相同，包含私密配置或符号链接的输入会拒绝。当前已验证服务继续兼容其原 `services.json` 二进制摘要；新版本目录必须有构建回执。

daemon身份准备好后，可显式指定其受限配置目录（默认本轮 `.local/sandbox-python-20261021`），准备独立PG/namespace，再核owner和精确ID，把本轮runner连接到 `orafo-python-chain-20261021` 网络。主PG和主服务不参与此流程。

```powershell
$env:ORAFO_PYTHON_TEST_AUTH_DIR = 'D:\orafo-private\python-test-identity'
node scripts/sandbox-python-test-env.mjs --prepare-only
# 核实runner标签及精确ID属于本轮后，才连接本轮专用网络。
docker network connect orafo-python-chain-20261021 orafo-sandbox-python-20261021
node scripts/sandbox-python-test-env.mjs --preflight-only
node scripts/sandbox-python-test-env.mjs
node scripts/verify-sandbox-python-chain.mjs
```

全新合成账户会先受到原会员容量门禁拒绝；验收首次创建账户后，只在这个独立测试PG配置developer测试会员，再重新跑链。新启动服务的命令路径为 `/service-bin/api`：

```powershell
$testName = (Get-Content -Raw .local/sandbox-python-control-20261021/private.json | ConvertFrom-Json).name
docker exec -e ORAFO_PROFILE=dev -e "ORAFO_DEV_MEMBERSHIP_USER=$testName" orafo-python-chain-api-20261021 /service-bin/api --configure-developer-membership
node scripts/verify-sandbox-python-chain.mjs
```

developer测试积分是fixture基线，不是购买或真实收费。`--preflight-only`只读核验TLS证书/私钥匹配与有效期、二进制回执、冻结迁移；缺件不会创建目录、写库或停服务。`--restart-services`在任何stop前执行同一预检，再核原服务精确ID及独立库无活动Run；不符即保留原两个服务。新源码的迁移若与既有冻结清单不同，也会拒绝，不删旧清单或拿新库冒充恢复。当前这次辅助修复只验了预检与缺件反例，没有替换已验v2服务，也不把新增构建入口当成再次部署通过。
