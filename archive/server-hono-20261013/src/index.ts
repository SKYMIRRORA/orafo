import { serve } from "@hono/node-server";
import { existsSync } from 'node:fs';
import { createApp } from "./app";
import { ensureSchema, openDatabase } from "./db";
import { openRebuildCatalog } from "./rebuild.ts";

const localEnv = new URL('../.env', import.meta.url);
if (existsSync(localEnv)) process.loadEnvFile(localEnv);
const port = Number(process.env.PORT ?? 8788);
const { db } = openDatabase();
await ensureSchema(db);

const catalog = openRebuildCatalog();
serve({ fetch: createApp(db, { catalog }).fetch, port, hostname: '127.0.0.1' }, (info) => {
  console.log(`ORAFO API http://127.0.0.1:${info.port}`);
});
