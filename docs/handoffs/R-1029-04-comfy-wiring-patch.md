# R-1029-04 P2：ComfyUI image.comfy 源码接线与历史重放清单

## 当前源码状态（2026-10-30，6e3a6fe6基线）

PR #13的5ce7a35d及后继85040474已将下列接线接入当前主线：Gateway字段和env构造、图像路由/独立能力/尺寸/分派，以及official model和boundChannel均已接。本轮由后端复核逐处源码，不再将这些位置列作待重放TODO；不得重复声明或用旧清单盖回新源。

五档为源码试点库里有：缺endpoint/key时available=false，模型缺省comfy-local不等于配置齐备；即使有配置，未进入正式价目仍由price_unavailable阻派。工作流是固定SDXL模板，仅填提示词和允许尺寸、MaxRefs=0，端点只HTTPS或回环HTTP；不接受调用者工作流JSON。现有假引擎测试不代表真实引擎、GPU/权重许可、商业品质或共享部署已验。整体开源工作流研究仍只定规则。

## 并行阶段原重放清单（历史）

以下是此前共享文件并行回退时保存的接线位置；当前七项及boundChannel已按上节复核落地，只保来源，不是新的实施指令：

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
