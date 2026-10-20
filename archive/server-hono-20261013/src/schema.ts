import { integer, sqliteTable, text } from "drizzle-orm/sqlite-core";

export const projects = sqliteTable("projects", {
  id: text("id").primaryKey(),
  title: text("title").notNull(),
  kind: text("kind").notNull(),
  style: text("style").notNull(),
  ratio: text("ratio").notNull(),
  prompt: text("prompt").notNull().default(""),
  cover: text("cover").notNull().default(""),
  favorite: integer("favorite", { mode: "boolean" }).notNull().default(false),
  updatedAt: integer("updated_at").notNull(),
  document: text("document").notNull(),
});

export const assets = sqliteTable("assets", {
  id: text("id").primaryKey(),
  name: text("name").notNull(),
  category: text("category").notNull(),
  image: text("image").notNull(),
  uploaded: integer("uploaded", { mode: "boolean" }).notNull().default(true),
  createdAt: integer("created_at").notNull(),
});
