import type { NewProjectInput } from "./store";
import type { Capability } from "./runtime";
import type { DirectoryEngine, DirectoryTool } from "./tool-directory";
import type { CreativeVideoCapability } from "./creative-tools";

export type LocalTool = DirectoryTool & {
  kind: "agent" | "image" | "video" | "audio";
  style: string;
  ratio: string;
  needsReference?: boolean;
  disabledReason?: string;
  promptHint: string;
  connectionName?: string;
  connectionKind?: string;
  requiresDedicatedFlow?: boolean;
};

const manualBoundaries = [
  "这里先保存创作要求并创建工程，不调用模型；生成时仍需确认模型与报价。",
  "生成结果先成为候选，采用、首帧和成片检查仍按原流程完成。",
] as const;
const storySteps = ["填写原始创作要求", "创建制作工程", "在画布整理剧本、人物与分镜", "确认模型与报价后继续制作"] as const;
const imageSteps = ["填写人物与画面要求", "创建图像工程", "确认模型与报价", "生成后人工核对与采用"] as const;
const engineReasons = {
  "video-smoothing": "处理需要当前服务确认 RIFE 专用引擎就绪，并核对真实视频原件。",
  "video-upscaler": "处理需要当前服务确认 Real-ESRGAN 专用引擎就绪，并核对真实视频原件。",
} as const;

export const LOCAL_TOOLS: readonly LocalTool[] = [
  { id: "layer-animation", requiresDedicatedFlow: true, name: "画板分层关键帧动画", englishName: "Layer Keyframe Animation", group: "animation", tags: ["动画", "画板", "关键帧"], summary: "读取原画板，为图层设置位置、旋转和透明度关键帧，预览并本地导出视频候选。", result: "未自动采用的画板动画视频候选", kind: "video", style: "画板原样", ratio: "16:9", promptHint: "选择已有分层画板，逐层设置线性关键帧。", steps: ["读取原画板与完整版本摘要", "设置并预览逐层关键帧", "冻结原任务，明确开始本地渲染", "核对视频候选后人工采用"], boundaries: ["此版本是画板位置、旋转与透明度动画，不包含角色骨骼或自动口型。", "最长5秒，12或24fps，最多16条动画轨；运行条件由实际固定Canvas/FFmpeg能力回执确认。", "输出保留原画板身份与版本，不自动采用，不调用模型。"] },
  { id: "ai-animation", name: "AI 动画", englishName: "AI Animation", group: "animation", tags: ["动画", "人物", "分镜"], summary: "从故事想法开始，准备角色、场景和动画分镜的制作要求。", result: "可继续制作的动画工程", kind: "agent", style: "手绘动画", ratio: "16:9", promptHint: "描述故事、主角、发生的事，以及希望呈现的动画风格。", steps: storySteps, boundaries: manualBoundaries },
  { id: "script-to-animation", name: "剧本转动画", englishName: "Script to Animation", group: "animation", tags: ["剧本", "动画", "分镜"], summary: "从已有剧本整理动画制作要求，进入画布继续拆解画面与声音。", result: "保存动画制作要求的工程", kind: "agent", style: "手绘动画", ratio: "16:9", promptHint: "简述原剧本和动画改编要求；完整原稿可在工程里导入和整理。", steps: storySteps, boundaries: ["此页先保存制作要求；原剧本正文在画布内单独整理，制作要求不能冒充原文。", ...manualBoundaries] },
  { id: "image-to-anime", name: "图片动漫化", englishName: "Image to Anime", group: "animation", tags: ["图像创作", "风格转换", "参考图"], summary: "上传真实参考图片，保存动漫风格和需要保留的画面要求。", result: "带参考上传流程的动漫化图像工程", kind: "image", style: "赛璐璐", ratio: "1:1", needsReference: true, promptHint: "例如保留人物五官、服装和构图，转换为赛璐璐风格。", steps: ["上传已获授权的参考原图", "保存风格与保留项", "在工程核对参考图与模型", "确认报价后生成并审阅候选"], boundaries: ["上传后的参考图须在工程里核对；准备工程不代表参考图已被模型读取。", "新画面不覆盖原图，人物与构图仍需人工检查。", ...manualBoundaries] },
  { id: "chibi-maker", name: "Q 版人物", englishName: "Chibi Maker", group: "animation", tags: ["人物", "图像创作", "Q版"], summary: "明确头身比、轮廓和识别点，准备原创 Q 版角色的图像要求。", result: "Q 版人物图像工程", kind: "image", style: "3D 动画", ratio: "1:1", promptHint: "写下人物外观、服装、头身比，以及必须保留的识别点。", steps: imageSteps, boundaries: ["Q 版造型需逐图核对，不自动保证跨图一致性。", ...manualBoundaries] },
  { id: "ugc-video", name: "种草口播视频", englishName: "UGC Video", group: "marketing", tags: ["广告营销", "口播", "视频创作"], summary: "围绕真实产品事实，准备口播、演示和结尾引导的制作要求。", result: "保存口播与产品要求的竖屏工程", kind: "agent", style: "电影写实", ratio: "9:16", promptHint: "写清产品事实、目标观众、口播重点和结尾引导。", steps: storySteps, boundaries: ["口播文案不冒充真实用户体验或代言，当前入口不提供口型同步。", ...manualBoundaries] },
  { id: "ai-ads", name: "AI 广告", englishName: "AI Ads", group: "marketing", tags: ["广告营销", "分镜", "视频创作"], summary: "从产品事实、受众和卖点开始，准备广告方案与镜头要求。", result: "广告视频制作工程", kind: "agent", style: "商业广告", ratio: "9:16", promptHint: "写下产品或服务、已有依据的卖点、受众，以及期待的行动。", steps: storySteps, boundaries: ["产品外观、卖点和文案需人工核对，生成画面不当作产品实拍。", ...manualBoundaries] },
  { id: "ai-film-maker", name: "AI 电影短片", englishName: "AI Film Maker", group: "marketing", tags: ["故事短片", "剧本", "视频创作"], summary: "把故事、表演意图和镜头语言组织成短片制作要求。", result: "电影短片制作工程", kind: "agent", style: "电影写实", ratio: "16:9", promptHint: "描述故事、人物、情绪与关键镜头，以及希望保留的内容。", steps: storySteps, boundaries: ["创建短片工程不代表成片、连续性或影片质量已验收。", ...manualBoundaries] },
  { id: "ai-influencer", name: "虚拟网红", englishName: "AI Influencer", group: "marketing", tags: ["人物", "社媒内容", "视频创作"], summary: "整理原创虚拟人物、内容定位和首条作品的制作要求。", result: "带人物与内容定位要求的制作工程", kind: "agent", style: "电影写实", ratio: "9:16", promptHint: "描述原创人物、观众、内容定位，以及首条作品想表达的内容。", steps: storySteps, boundaries: ["人物与声音的使用权需确认，不自动运营账号、发布作品或建立长期人物版本库。", ...manualBoundaries] },
  { id: "video-smoothing", requiresDedicatedFlow: true, name: "视频补帧", englishName: "AI Video Smoothing", group: "video", tags: ["视频处理", "补帧"], summary: "通过专用 AI 引擎提高真实视频的帧率。", result: "保留来源的新视频文件", kind: "video", style: "电影写实", ratio: "16:9", promptHint: "选择视频原件并核对目标帧率。", connectionKind: "本地引擎", connectionName: "视频补帧引擎", steps: ["选择视频原件", "核对帧率与专用引擎", "明确开始处理", "核对新文件"], boundaries: [engineReasons["video-smoothing"], "普通视频生成能力不代表已经具备补帧能力。"] },
  { id: "video-upscaler", requiresDedicatedFlow: true, name: "视频超分", englishName: "Video Upscaler", group: "video", tags: ["视频处理", "超分"], summary: "通过专用 AI 引擎放大并重建真实视频画面。", result: "保留来源的新视频文件", kind: "video", style: "电影写实", ratio: "16:9", promptHint: "选择视频原件并核对放大倍率。", connectionKind: "本地引擎", connectionName: "视频超分引擎", steps: ["选择视频原件", "核对倍率与专用引擎", "明确开始处理", "检查细节与新文件"], boundaries: [engineReasons["video-upscaler"], "普通缩放或视频生成不冒充 AI 超分。"] },
  { id: "characters", requiresDedicatedFlow: true, name: "长期人物", englishName: "Character Library", group: "animation", tags: ["人物", "素材管理"], summary: "保存核对过的人物基准版本，为不同作品固定使用的版本。", result: "可复用的人物基准版本与工程绑定", kind: "image", style: "电影写实", ratio: "1:1", promptHint: "选择人物基准与识别点。", steps: ["选择基准原图与人物识别点", "人工核对并保存版本", "为工程人物固定版本", "生成后逐张核对与采用"], boundaries: ["普通人物图像工程不等于长期人物版本库。"] },
  { id: "ugc-lipsync", requiresDedicatedFlow: true, name: "UGC 口型同步", englishName: "UGC Lip Sync", group: "marketing", tags: ["口型同步", "视频处理", "配音"], summary: "使用同一工程的真实视频与声音，处理人物对嘴并检查候选。", result: "供核对口型的候选视频", kind: "video", style: "电影写实", ratio: "9:16", promptHint: "选择同一工程的原视频和原音频。", steps: ["选择同工程原视频与音频", "检查双来源与处理范围", "明确开始并保留原任务", "核对新候选后再采用"], boundaries: ["普通视频生成与配音能力不能证明口型同步已接通。"] },
];

const serviceDefinitions = [
  { id: "service-text", tags: ["文字创作", "剧本"], capability: "text.generate", name: "文字生成服务", englishName: "Text Generation", kind: "agent", result: "文字创作工程", summary: "查看文字生成能力配置，先整理故事与文字要求。" },
  { id: "service-image", tags: ["图像创作", "人物", "场景"], capability: "image.generate", name: "图像生成服务", englishName: "Image Generation", kind: "image", result: "图像创作工程", summary: "查看图像生成能力配置，先准备画面描述与风格。" },
  { id: "service-video", tags: ["视频创作", "分镜"], capability: "video.generate", name: "视频生成服务", englishName: "Video Generation", kind: "video", result: "视频创作工程", summary: "查看视频生成能力配置，先整理镜头与动作要求。" },
  { id: "service-audio", tags: ["声音", "配音"], capability: "audio.tts", name: "语音生成服务", englishName: "Text to Speech", kind: "audio", result: "声音创作工程", summary: "查看语音生成能力配置，先准备文本与声音要求。" },
] as const;

export const LOCAL_CONNECTION_TOOLS: readonly LocalTool[] = [
  ...serviceDefinitions.map(service => ({
    id: service.id, name: service.name, englishName: service.englishName, group: "services", tags: service.tags, summary: service.summary,
    result: service.result, kind: service.kind, style: "电影写实", ratio: "16:9", promptHint: "描述本次作品的内容和要求。",
    connectionName: service.name, connectionKind: "模型服务", steps: storySteps,
    boundaries: ["能力回执只说明当前服务配置，不代表已安装插件、调用成功或输出质量通过。", ...manualBoundaries],
  })),
  ...LOCAL_TOOLS.filter(tool => tool.connectionKind === "本地引擎"),
];

export function getLocalTool(id: string): LocalTool | undefined {
  return LOCAL_TOOLS.find(tool => tool.id === id) ?? LOCAL_CONNECTION_TOOLS.find(tool => tool.id === id);
}

// Keep the choices aligned with createProject's poster boards and story ratios.
const imageRatios = ["16:9", "9:16", "1:1", "3:4", "4:5", "4:3", "2.35:1"] as const;
const storyRatios = ["16:9", "9:16", "1:1", "2.35:1"] as const;

export function localToolRatios(tool: Pick<LocalTool, "kind">): readonly string[] {
  return tool.kind === "image" ? imageRatios : storyRatios;
}

export function localToolInput(tool: LocalTool, input: { title: string; prompt: string; ratio?: string; style?: string; cover?: string }): NewProjectInput {
  if (tool.disabledReason) throw new Error(tool.disabledReason);
  if (tool.requiresDedicatedFlow) throw new Error("请打开此工具的专用表单，核对原件、参数与原任务。");
  if (!input.title.trim() || input.title.trim().length > 60) throw new Error("作品名称须为 1 至 60 个字符。");
  if (!input.prompt.trim()) throw new Error("请先填写创作要求。");
  if (input.prompt.length > 4000) throw new Error("创作要求最多 4000 个字符，请精简后再创建。");
  const ratio = input.ratio ?? tool.ratio;
  if (!localToolRatios(tool).includes(ratio)) throw new Error("这个创作类型不支持所选画面比例。");
  if (tool.needsReference && !input.cover?.startsWith("data:image/")) throw new Error("先上传参考图片原件，不能只填网址或文件名。");
  return {
    title: input.title.trim(), prompt: input.prompt, kind: tool.kind,
    style: input.style ?? tool.style, ratio,
    ...(input.cover ? { cover: input.cover } : {}),
  };
}

/** Capability receipts describe configuration only. They never execute a model or install a plugin. */
export function connectionReceipts(capabilities?: readonly Capability[], videoCapabilities?: readonly CreativeVideoCapability[]): readonly DirectoryEngine[] {
  const receipts: DirectoryEngine[] = [];
  for (const service of serviceDefinitions) {
    const capability = capabilities?.find(item => item.id === service.capability);
    if (!capability) continue;
    receipts.push({ id: service.id, available: capability.available, engine: capability.model || "当前服务", reason: capability.available ? "本机服务已配置此模型能力，供应商连通性仍待实际执行核对。" : "本机服务未将此模型能力配置为可用。", ...(capability.available ? { readyLabel: "已配置", description: "本机服务已配置此模型能力；实际生成仍需确认模型和报价，供应商连通性以执行结果为准。" } : {}) });
  }
  for (const tool of LOCAL_TOOLS.filter(item => item.connectionKind === "本地引擎")) {
    const capability = videoCapabilities?.find(item => item.id === tool.id);
    if (capability) receipts.push(capability);
  }
  return receipts;
}
