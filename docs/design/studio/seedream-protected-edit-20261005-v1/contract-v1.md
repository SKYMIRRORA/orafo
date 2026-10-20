# P03 独立 Seedream 编辑通道

## 当前边界与来源

父源为已封1344 `backend-build-story-preview-speech-v1`，manifest `9721c1f0893fe0688599a601863d9f693ae67ac74703aef245d342c25033365d`。本片不修改旧冻结源、运行时、环境或供应商凭据；只进行 mock HTTP、真实隔离 PG/本地 PNG 测试。已有 source/mask、单 Run/Attempt、reservation、恢复和候选采用继续复用。

已读 SY `internal/model/seedream_edit.go` 的JSON适配结构，不读 `.env`。不沿用其静默截断参考数组或向 Pro 发送不支持的 sequential 参数。技术依据为火山方舟官方[图片 API](https://docs.volcengine.com/docs/ark/image-generation-api?lang=zh&redirect=1)与[模型说明](https://docs.volcengine.com/docs/ark/seedream-4-0-5-0?lang=zh)。2026-10-05核对到 Pro 只生成单图，不支持 sequential_image_generation/stream；输出总像素921600–4624220、宽高比1/16–16；支持base64图片输入与输出。官方 output_tokens 是图片像素用量，不能因它是图像而抹掉已报告用量。

## 配置和不可变性

新增 ORAFO_IMAGE_EDIT_PROTOCOL=seedream-5-pro、ORAFO_IMAGE_EDIT_MODEL=doubao-seedream-5-0-pro-260628、ORAFO_IMAGE_EDIT_API_KEY；复用仅编辑专用 ORAFO_IMAGE_EDIT_ENDPOINT 作为完整 generations URL。新增三项全空时保持旧 multipart 通道、MiniMax生成/人物引用所有旧wire和方法依赖hash。任意新项非空即必须完整匹配专用配置，未知协议、模型别名、部分配置均派发前拒绝。不会继承普通图像的key/model补齐Seedream。

方法图像生成的原依赖不加入此通道。新编辑计划单独固定协议/模型/端点路由身份/合成算法，凭据轮换不属于内容hash。旧无专用pin的未派发编辑Run不能切换到新协议自动发送，须作者新建Run；旧已收妥或unknown的Attempt仍按原恢复路径，不能新POST。

## 小型 typed 扩展

ImageEditSpec 增加可选 providerPlan。仅新通道保存 `{schemaVersion:1, adapter:"seedream-5-pro-json-v1", model:"doubao-seedream-5-0-pro-260628", configurationDigest:SHA256, preservation:"local-mask-composite-v1"}`。这个计划由服务器构造，客户端请求仍只接受原source/mask/take字段；不得提交配置或能力。providerPlan进入原frozenImageEdit和imageEditInputDigest；为空时omitempty保持所有旧准入字节/hash。

worker在首次派发前核对当前编辑配置，原Run锁内再次核对完整原准入、输入、计划和Attempt配置digest。暂时配置不可用不能写durable业务拒绝。GET原准入不重算当前配置，读历史不能把已接受改成拒绝。OpenAPI/DTS增加此可选字段；现有FE的严格完整字节校验必须按精确Go字段顺序兼容该字段，不放宽其他字段或直接信任未知JSON。

## 供应商请求与保护

固定单张原图、一个输出、PNG、b64_json、完整源尺寸；不存在 n/stream/sequential/mask 伪参数，无URL素材与输出下载，无重定向和自动retry。源尺寸不能满足Pro下限则明确拒绝，不放大缩小后冒充原图编辑。转换为PNG的真实提交字节需保留其SHA与原Asset SHA的关系。

供应商没有原生mask。本片沿用已存在白色涂抹可编辑蒙版；可以把其包围矩形作为明确的自然语言坐标提示，但这只说明意图，不证明模型遵守蒙版，也不将包围框外误视为蒙版。任意外部返回始终先写原spool；本地原CompositeProtected按原mask合成并逐像素核对保护区域。合成图是新候选，原返回不是最终严格保护图。

provenance在新通道明确包含原供应商图片SHA/字节数、原source/mask SHA、实际提交PNG SHA、最终合成SHA、确定性recipe、localComposite=true和providerMaskSupported=false。原spool字节不覆盖；原权限/删除隐私清理规则照常生效。原结果尺寸不匹配、解码/完整性失败或原件失效时保留原结果并hold，不重采样、不再生成。已有candidate_only语义不变。

## 用量和 UI

供应商实际报告的图片 output_tokens、input_images、generated_images及requestId保留为原结果事实；未报告就标未知，不推断费用。兼容Run字段不作为上游max_output参数发送；一次图片/一次Attempt额度继续原reservation。

沿用现有局部编辑页面及控件，只修改既有说明，明确“模型参考原图生成，本地按蒙版合成；区域外像素经本地验证”。尺寸/配置不支持在提交前解释。无需新控件或未审版式。真实UI/有限provider验证由Root在mock与PG封件后执行。

## 有意义验证

1. 空配置所有旧wire/hash exact；独立编辑配置不影响已固定MiniMax生成/reference依赖；不完整/错误模型/协议拒绝。
2. mock接收真实1024PNG，只1JSON POST、原source数据URI、固定输出尺寸/格式；无multipart/mask/sequential/stream/URL输出下载，redirect不跟随。
3. 64x64、超范围、错误比例、图片/蒙版尺寸错等在POST前拒绝。多输出/URL-only/损坏PNG拒绝；返回尺寸不符在本地hold且原bytes保留。
4. 原outside RGBA16逐像素相同，raw与composite SHA不同；原spool不变，provider用量不篡改；本地Sink首次失败恢复只重登记，provider仍一次。
5. 真实PG准入POST失答→GET原canonical恢复，配置切换0Attempt/0POST；权限/源修订/unknown继续阻断。旧legacy回执不伪补pin。

无需新增迁移或调度器。暂不宣称Seedream现场已验证，不修改供应商配置。
