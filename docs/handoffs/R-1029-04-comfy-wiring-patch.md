# R-1029-04 P2：ComfyUI image.comfy 接线补丁（已合入）

2026-10-30。适配器实现与测试、以及共享文件接线，已随 [#13](https://github.com/SKYMIRRORA/orafo/pull/13) squash 合入 `origin/master`：`5ce7a35d0`（`feat(gateway): R-1029-04 P2 ComfyUI image.comfy pilot + wiring`）。

本 follow-up 分支另有本地重接提交 `36608e9bb`（`fix(gateway): rewire ComfyImage per R-1029-04 patch`），用于并行回退后把共享文件接线再次钉回 tip。

本文件原为并行分支回退时的「一次性重接」清单；**接线已在 tip 落地，勿再按旧清单重复加字段/路由**（每处先 grep，已有则跳过）。

## 合入后 tip 核对

已在 gateway 包核实存在：

1. `gateway.go`：`ComfyImage Channel` + `g.ComfyImage = comfyImageFromEnv()`
2. `image_providers.go`：`comfy-local` 路由（protocol `comfy`，门闩为 `comfyImageValid`：https 或回环 http）
3. `namedImageCapabilities()`：专用 `image.comfy` Capability（`comfy-local` 不走通用 qwen id 映射）
4. `namedImageSizeAllowed()`：protocol `comfy` 仅 1024x1024 / 1536x1024 / 1024x1536（空画幅默认允许，引擎侧回落 1024²）
5. `generateNamedImage()`：`route.Protocol == "comfy"` → `generateComfyImage`
6. `model_catalog.go`：`comfy-local` official model（Wait `2min`）+ `image.comfy` boundChannel（Type `comfy`）
7. `comfy_image.go` / `comfy_image_test.go`：适配器与单测

验证：`go test ./internal/gateway/ -run 'Comfy|Sovits|ComfyLocal' -count=1`；gateway 整包、vet。

## 仍开放边界（非本薄片）

- `comfy-local` **未定价**（价目建议另按原门批准；未批准前 `QuoteCall` 返回 `price_unavailable` 不发引擎）
- 引擎未配置时 capability `available=false` / desk `Ready=false`
- 工作流模板固定 SDXL；调用者只能选提示词与画幅，绝不接受调用者工作流 JSON
- 端点仅 https 或回环 http（`ORAFO_COMFY_BASE_URL` / `ORAFO_COMFY_MODEL` / `ORAFO_COMFY_API_KEY`）
- 真实 Comfy 引擎部署 / GPU 主机 / 共享主台启用：需 ops 窗口，不在本文档薄片范围

## 历史重接清单（仅存档，已执行）

以下为合入前草稿，保留防误读；**不要再执行**：

1. gateway.go 结构体加 `ComfyImage Channel`；`gatewayFromEnv` 加 `g.ComfyImage = comfyImageFromEnv()`
2. image_providers.go `imageRoutes()` 追加 `comfy-local` 路由块
3. `namedImageCapabilities()` 暴露 `image.comfy`
4. `namedImageSizeAllowed()` case `"comfy"` 画幅白名单
5. `generateNamedImage()` protocol `comfy` 分派
6. model_catalog.go `officialModels` 加 `comfy-local`
7. model_catalog.go `boundChannel` case `"image.comfy"`
