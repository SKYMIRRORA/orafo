# R-1029-04 P2：ComfyUI image.comfy 接线补丁（重放说明）

2026-10-30。适配器实现与测试已随提交入库；以下八处接线在共享文件（gateway.go / image_providers.go / model_catalog.go）上，本轮因并行分支操作反复回退未能稳定落地。树稳定后按本清单一次性重接（每处先 grep 确认缺才加，防重复声明）：

1. gateway.go 结构体（QwenImage, LocalImage 行后）：
   - 加 `ComfyImage Channel`（若已有该字段则跳过，勿重复声明）
   - gatewayFromEnv 在 `g.LocalImage = localImageFromEnv()` 后加 `g.ComfyImage = comfyImageFromEnv()`
2. image_providers.go imageRoutes()（qwen-image-2.1 local 路由块后）：
   - `if channelValid(g.ComfyImage) && g.ComfyImage.Model == "comfy-local" { routes = append(routes, imageRoute{ID: "comfy-local", Protocol: "comfy", Model: g.ComfyImage.Model, Adapter: comfyImageAdapter, Channel: g.ComfyImage, MaxRefs: 0, PromptRunes: 2000}) }`
3. namedImageCapabilities()：case "comfy-local" → id = "image.comfy"
4. namedImageSizeAllowed()：case "comfy": 只允许 1024x1024 / 1536x1024 / 1024x1536
5. generateNamedImage() 开头（route 解析后）：`if route.Protocol == "comfy" { return g.generateComfyImage(ctx, r) }`
6. model_catalog.go officialModels：qwen-image-2.1 行后加 comfy-local 行（endpoints ["image.comfy"]，vendor selfhosted）
7. model_catalog.go boundChannel：case "image.comfy" → BoundChannel{Name: "ComfyUI 本机", Type: "comfy"}

验证：`go test ./internal/gateway/ -run 'Comfy|Sovits' -count=1` 全绿（6+7 项）；gateway 整包、vet、go build ./internal/... exit 0。

边界：comfy-local 未定价（价目 1里/张建议另按原门批准，未批准前 QuoteCall 返回 price_unavailable 不发引擎）；引擎未配置时 capability available=false；工作流模板固定 SDXL，调用者只能选提示词与画幅，绝不接受调用者工作流 JSON；端点仅 https 或回环 http（ORAFO_COMFY_BASE_URL / ORAFO_COMFY_MODEL / ORAFO_COMFY_API_KEY）。
