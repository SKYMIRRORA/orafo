/** User-facing product brand (R-1020-39). Not for package/env/API identifiers. */
export const BRAND_EN = 'somart';
export const BRAND_ZH = '梦绘星图';
export const BRAND_SLOGAN = '创造你眼中的世界';
/** Primary chrome wordmark in zh-CN shell. */
export const BRAND_NAME = BRAND_ZH;
/** Title / metadata pair. */
export const BRAND_PAIR = `${BRAND_ZH} · ${BRAND_EN}`;
/** Collapsed rail / community latin mark letter (was O for ORAFO). */
export const BRAND_MARK_LETTER = 's';
/** Personal-center plugin preference chrome (latin product mark). */
export const BRAND_PLUGIN_LABEL = `${BRAND_EN} Plugin`;

/** Capability family labels for user-facing config hints (no internal env prefix). */
export const CAPABILITY_CONFIG_FAMILY = {
  text: "文本生成相关配置",
  image: "图片生成相关配置",
  image_edit: "图像编辑相关配置",
  video: "视频生成相关配置",
  tts: "语音合成相关配置",
  asr: "语音识别相关配置",
  dictation: "语音输入相关配置",
} as const;

export type CapabilityConfigFamily = keyof typeof CAPABILITY_CONFIG_FAMILY;

/** Fill backend/.env.local then restart — honest; omit internal env prefix. */
export function capabilityConfigFillHint(family: CapabilityConfigFamily): string {
  return `在 backend/.env.local 填写${CAPABILITY_CONFIG_FAMILY[family]}后重新运行 npm run dev`;
}

/** Check backend/.env.local then restart — model-status row hint. */
export function capabilityConfigCheckHint(family: CapabilityConfigFamily): string {
  return `检查 backend/.env.local 中的${CAPABILITY_CONFIG_FAMILY[family]}与模型支持情况，修改后重新运行 npm run dev`;
}
