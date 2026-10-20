import { mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createClient } from "@libsql/client";
import type { Client } from "@libsql/client";
import { sql } from "drizzle-orm";
import { drizzle } from "drizzle-orm/libsql";
import type { LibSQLDatabase } from "drizzle-orm/libsql";
import * as schema from "./schema";

const serverRoot = fileURLToPath(new URL("../", import.meta.url));
const defaultFile = path.join(serverRoot, "data", "orafo.db");

export type Database = LibSQLDatabase<typeof schema>;

export function databaseUrl() {
  const configured = process.env.DATABASE_URL;
  if (configured) return configured;
  return `file:${defaultFile.replaceAll("\\", "/")}`;
}

export function openDatabase(url = databaseUrl()): { db: Database; client: Client } {
  if (url.startsWith("file:")) {
    const filePath = url.slice("file:".length);
    if (filePath && filePath !== ":memory:") {
      mkdirSync(path.dirname(path.resolve(filePath)), { recursive: true });
    }
  }
  const client = createClient({ url });
  const db = drizzle(client, { schema });
  return { db, client };
}

export async function ensureSchema(db: Database) {
  await db.run(sql`
    CREATE TABLE IF NOT EXISTS projects (
      id TEXT PRIMARY KEY,
      title TEXT NOT NULL,
      kind TEXT NOT NULL,
      style TEXT NOT NULL,
      ratio TEXT NOT NULL,
      prompt TEXT NOT NULL DEFAULT '',
      cover TEXT NOT NULL DEFAULT '',
      favorite INTEGER NOT NULL DEFAULT 0,
      updated_at INTEGER NOT NULL,
      document TEXT NOT NULL
    )
  `);
  await db.run(sql`
    CREATE TABLE IF NOT EXISTS assets (
      id TEXT PRIMARY KEY,
      name TEXT NOT NULL,
      category TEXT NOT NULL,
      image TEXT NOT NULL,
      uploaded INTEGER NOT NULL DEFAULT 1,
      created_at INTEGER NOT NULL
    )
  `);
}
