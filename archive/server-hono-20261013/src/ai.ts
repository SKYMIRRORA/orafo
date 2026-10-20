import { Hono } from 'hono';
import { authorizeLocalAi, createAiHandler } from '../../web/lib/server/astra.ts';

export function createAiRoutes() {
 const app = new Hono();
 const handle = createAiHandler({ apiKey: () => process.env.OPENAI_API_KEY, enabled: () => process.env.ORAFO_AI_ENABLED !== 'false', authorize: authorizeLocalAi });
 app.all('/:action', c => handle(c.req.raw, c.req.param('action')));
 return app;
}
