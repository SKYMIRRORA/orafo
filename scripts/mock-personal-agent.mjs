import { createServer } from 'node:http';
import { pathToFileURL } from 'node:url';
import { mockImage } from './lib/png.mjs';

// A loopback-only provider fixture for exercising the actual API/worker/Gateway.
// Browser tests do not replace runtime responses or manufacture task outcomes.
export async function startPersonalAgentMock({ port = 8808 } = {}) {
  const queue = [];
  const calls = { text: [], images: [] };
  let imageDelayMs = 0;
  const send = (res, status, body) => { res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(body)); };
  const read = async req => {
    const chunks = []; let size = 0;
    for await (const chunk of req) { size += chunk.length; if (size > 1_048_576) throw new Error('request too large'); chunks.push(chunk); }
    return JSON.parse(Buffer.concat(chunks).toString('utf8') || '{}');
  };
  const server = createServer(async (req, res) => {
    try {
      const path = new URL(req.url, 'http://127.0.0.1').pathname;
      if (req.method === 'GET' && path === '/__mock/requests') return send(res, 200, { ...calls, remaining: queue.length });
      if (req.method === 'POST' && path === '/__mock/plan') {
        const body = await read(req);
        if (!Array.isArray(body.responses) || body.responses.length > 24) return send(res, 400, { error: 'invalid_plan' });
        queue.splice(0, queue.length, ...body.responses);
        imageDelayMs = Number.isInteger(body.imageDelayMs) ? Math.min(20_000, Math.max(0, body.imageDelayMs)) : 0;
        if (body.reset) { calls.text.length = 0; calls.images.length = 0; }
        return send(res, 200, { ok: true, remaining: queue.length });
      }
      if (req.method !== 'POST' || req.headers.authorization !== 'Bearer personal-agent-test-only') return send(res, 401, { error: 'synthetic_test_auth_required' });
      const body = await read(req);
      if (path === '/v1/chat/completions') {
        const planned = queue.shift();
        calls.text.push({ at: Date.now(), body, operationId: req.headers['idempotency-key'] });
        if (!planned) return send(res, 503, { error: 'test_plan_exhausted' });
        if (planned.delayMs) await new Promise(resolve => setTimeout(resolve, Math.min(20_000, planned.delayMs)));
        if (planned.disconnect) { res.destroy(); return; }
        if (planned.requireToolMessage && !body.messages?.some(message => message.role === 'tool')) return send(res, 400, { error: 'tool_result_missing' });
        const message = planned.message ?? { role: 'assistant', content: planned.text ?? '隔离测试回复。' };
        return send(res, planned.status ?? 200, { id: `personal-text-${calls.text.length}`, choices: [{ message, finish_reason: message.tool_calls?.length ? 'tool_calls' : 'stop' }], usage: { prompt_tokens: 24, completion_tokens: 60 } });
      }
      if (path === '/v1/image_generation') {
        const width = Number(body.width), height = Number(body.height);
        if (!Number.isInteger(width) || !Number.isInteger(height) || width < 1 || height < 1 || width > 4096 || height > 4096) return send(res, 400, { error: 'invalid_image_size' });
        calls.images.push({ at: Date.now(), prompt: body.prompt, width, height });
        if (imageDelayMs) await new Promise(resolve => setTimeout(resolve, imageDelayMs));
        return send(res, 200, { id: `personal-image-${calls.images.length}`, data: { image_base64: [mockImage(width, height, 'PERSONAL AGENT TEST').toString('base64')] }, base_resp: { status_code: 0, status_msg: 'success' } });
      }
      return send(res, 404, { error: 'unsupported_fixture_route' });
    } catch { if (!res.headersSent) send(res, 400, { error: 'invalid_fixture_request' }); }
  });
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(port, '127.0.0.1', resolve); });
  return { url: `http://127.0.0.1:${server.address().port}`, calls, close: () => new Promise(resolve => { server.close(resolve); server.closeAllConnections?.(); }) };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const mock = await startPersonalAgentMock({ port: Number(process.env.ORAFO_PERSONAL_MOCK_PORT || 8808) });
  process.stdout.write(`Personal agent provider fixture ${mock.url}\n`);
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => { void mock.close().then(() => process.exit(0)); });
}
