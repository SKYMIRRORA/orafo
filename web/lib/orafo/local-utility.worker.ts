import { runLocalUtility } from './local-utility-engine';
import { shownError } from './shown-error';

type Request = { id: string; input: string; options?: Record<string, string> };
const workerScope = self as unknown as { onmessage: ((event: MessageEvent<Request>) => void) | null; postMessage: (value: unknown) => void };

workerScope.onmessage = event => {
  try {
    const request = event.data;
    if (!request || typeof request.id !== 'string' || typeof request.input !== 'string' || request.options && (typeof request.options !== 'object' || Object.values(request.options).some(value => typeof value !== 'string'))) throw new Error('工具输入格式无效。');
    workerScope.postMessage({ ok: true, result: runLocalUtility(request.id, request.input, request.options) });
  } catch (error) {
    workerScope.postMessage({ ok: false, error: shownError(error, '本机处理失败。') });
  }
};
