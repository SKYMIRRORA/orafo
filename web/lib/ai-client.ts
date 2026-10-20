import { aiInputSchema, type AiAction, type AiInput, type AiResponse } from './ai-contract.ts';

export class AiClientError extends Error {
 readonly loginRequired: boolean;
 constructor(message: string, loginRequired = false) { super(message); this.loginRequired = loginRequired; }
}

export async function requestAi(action: AiAction, input: AiInput, signal: AbortSignal): Promise<AiResponse> {
 const parsed = aiInputSchema.safeParse(input);
 if (!parsed.success) throw new Error('内容超出 AI 处理范围，请缩短提示词或减少节点后重试');
 if (signal.aborted) throw new DOMException('Cancelled', 'AbortError');
 throw new AiClientError(`剧本助手正在切换到本机后端，暂时不可用（${action}）`);
}

// Same-origin bundled references and uploaded data URLs only. Never send an arbitrary URL to the server.
export async function readAiReference(source: string, signal: AbortSignal): Promise<string | undefined> {
 if (!source) return undefined;
 if (/^data:image\/(jpeg|png|webp);base64,/.test(source)) return source;
 if (!source.startsWith('/images/') && !source.startsWith('data:image/avif;')) return undefined;
 const response = await fetch(source, { signal });
 if (!response.ok) throw new Error('无法读取参考图');
 const blob = await response.blob();
 if (blob.size > 2 * 1024 * 1024) throw new Error('参考图需小于 2 MB');
 if (blob.type === 'image/avif') throw new Error('AI 参考图请使用 JPG、PNG 或 WebP 格式');
 return new Promise((resolve, reject) => {
  const reader = new FileReader();
  const abort = () => reader.abort();
  signal.addEventListener('abort', abort, { once: true });
  reader.onloadend = () => { signal.removeEventListener('abort', abort); if (signal.aborted) reject(new DOMException('Cancelled', 'AbortError')); else if (typeof reader.result === 'string') resolve(reader.result); else reject(new Error('无法读取参考图')); };
  reader.readAsDataURL(blob);
  if (signal.aborted) reader.abort();
 });
}
