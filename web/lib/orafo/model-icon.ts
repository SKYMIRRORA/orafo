// Supplier marks from Lobe Icons 1.95.1 (https://lobehub.com/icons, MIT).
// Files live in web/public/model-icons. Wan is the mark new-api keeps beside that set.
// The first matching rule wins, so a product name stays ahead of its parent company.

export type ModelIconSource = {
  id?: string;
  name?: string;
  configuredModel?: string;
};

const RULES: { icon: string; test: RegExp }[] = [
  { icon: "sora", test: /sora/ },
  { icon: "dalle", test: /dall-?e/ },
  { icon: "openai", test: /openai|chatgpt|\bgpt-|\bcodex\b|\bwhisper\b|text-embedding-3|text-embedding-ada/ },
  { icon: "claude", test: /claude/ },
  { icon: "anthropic", test: /anthropic/ },
  { icon: "gemini", test: /gemini|gemma|nano-banana/ },
  { icon: "vertexai", test: /\bveo[-.]|\bveo\b/ },
  { icon: "grok", test: /\bgrok\b|\bxai\b|\bx-ai\b/ },
  { icon: "deepseek", test: /deepseek/ },
  { icon: "jimeng", test: /jimeng|seedream|seededit|seedance/ },
  { icon: "doubao", test: /doubao|volcengine/ },
  { icon: "bytedance", test: /bytedance|\bseed-/ },
  { icon: "wan", test: /\bwanx\b|\bwan\d|\bwan\b/ },
  { icon: "qwen", test: /qwen|qwq|qvq|tongyi/ },
  { icon: "hailuo", test: /hailuo/ },
  { icon: "minimax", test: /minimax|\babab\b|(?:^|[\s/.])image-\d/ },
  { icon: "kling", test: /kling/ },
  { icon: "vidu", test: /vidu/ },
  { icon: "elevenlabs", test: /eleven/ },
  { icon: "suno", test: /\bsuno\b/ },
  { icon: "udio", test: /\budio\b/ },
  { icon: "fishaudio", test: /fishaudio|fish-audio/ },
  { icon: "flux", test: /\bflux\b/ },
  { icon: "midjourney", test: /midjourney|\bmj[-_]/ },
  { icon: "ideogram", test: /ideogram/ },
  { icon: "recraft", test: /recraft/ },
  { icon: "runway", test: /\brunway\b/ },
  { icon: "pika", test: /\bpika\b/ },
  { icon: "pixverse", test: /pixverse/ },
  { icon: "luma", test: /\bluma\b/ },
  { icon: "kolors", test: /kolors/ },
  { icon: "cogvideo", test: /cogvideo/ },
  { icon: "cogview", test: /cogview/ },
  { icon: "hunyuan", test: /hunyuan/ },
  { icon: "kimi", test: /\bkimi\b/ },
  { icon: "moonshot", test: /moonshot/ },
  { icon: "zhipu", test: /zhipu|chatglm|\bglm-/ },
  { icon: "wenxin", test: /wenxin|\bernie\b/ },
  { icon: "spark", test: /iflytek|sparkdesk|\bspark\b/ },
  { icon: "stepfun", test: /stepfun|\bstep-/ },
  { icon: "baichuan", test: /baichuan/ },
  { icon: "internlm", test: /internlm/ },
  { icon: "yi", test: /(?:^|[\s/.])yi[-_]/ },
  { icon: "mistral", test: /mistral|mixtral|codestral|pixtral/ },
  { icon: "meta", test: /\bllama\b|\bmeta\b/ },
  { icon: "cohere", test: /cohere|\bcommand-/ },
  { icon: "nvidia", test: /nvidia|nemotron/ },
  { icon: "perplexity", test: /perplexity|\bsonar-/ },
  { icon: "microsoft", test: /microsoft|(?:^|[\s/.])phi[-_]/ },
  { icon: "stability", test: /stability|stable-diffusion|stable-image|\bsdxl\b/ },
  { icon: "bfl", test: /black-forest|\bbfl\b/ },
  { icon: "aws", test: /\bnova-|\btitan-|\baws\b/ },
  { icon: "ai21", test: /ai21|\bjamba\b/ },
  { icon: "ai360", test: /360gpt|360zhinao/ },
  { icon: "cloudflare", test: /cloudflare/ },
  { icon: "jina", test: /\bjina\b/ },
  { icon: "baai", test: /\bbaai\b|\bbge-/ },
  { icon: "nousresearch", test: /nousresearch|\bhermes-/ },
  { icon: "xiaomimimo", test: /xiaomimimo|\bmimo-/ },
  { icon: "meshy", test: /meshy/ },
  { icon: "tripo", test: /tripo/ },
  { icon: "happyhorse", test: /happyhorse|\bhedra\b/ },
  { icon: "fal", test: /fal\.ai|(?:^|[\s/.])fal[-_]/ },
  { icon: "fireworks", test: /fireworks/ },
  { icon: "groq", test: /\bgroq\b/ },
  { icon: "openrouter", test: /openrouter/ },
  { icon: "together", test: /\btogether\b/ },
  { icon: "siliconcloud", test: /siliconcloud|siliconflow/ },
  { icon: "sensenova", test: /sensenova|sensechat/ },
  { icon: "azureai", test: /azure-?ai/ },
  { icon: "azure", test: /\bazure\b/ },
  { icon: "bedrock", test: /bedrock/ },
  { icon: "alibaba", test: /\balibaba\b/ },
  { icon: "alibabacloud", test: /alibabacloud|\baliyun\b|\bdashscope\b/ },
];

export function resolveModelIcon(model: ModelIconSource | string) {
  const text = (typeof model === "string" ? model : [model.id, model.name, model.configuredModel].filter(Boolean).join(" ")).trim().toLowerCase();
  if (!text) return null;
  return RULES.find(rule => rule.test.test(text))?.icon ?? null;
}

export function modelIconSrc(icon: string) {
  return `/model-icons/${icon}.${icon === "wan" ? "png" : "svg"}`;
}

export function modelIconKnockout(icon: string) {
  return icon === "wan";
}
