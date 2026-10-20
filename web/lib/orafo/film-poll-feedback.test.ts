import { readFileSync } from "node:fs";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import { OrafoApiError } from "./http";
import { filmPollFailureMessage } from "./film-poll-feedback";

describe("film background-read failures", () => {
  it("identifies expiry without suggesting retrying a generation or losing original receipts", () => {
    const notice = filmPollFailureMessage(new OrafoApiError(401, { code: "unauthorized", message: "expired" }));
    expect(notice).toContain("重新登录");
    expect(notice).toContain("原运行与候选保留");
    expect(notice).toContain("没有重新发送");
  });

  it.each([new Error("network"), new OrafoApiError(503, { code: "unavailable", message: "offline" })])("keeps the last observed state during a read failure", error => {
    expect(filmPollFailureMessage(error)).toContain("保留上次读取的状态");
  });

  it("keeps the polling catch isolated from operation feedback and observed items/runs/capacity", () => {
    const source = readFileSync(new URL("../../components/canvas/film-production.tsx", import.meta.url), "utf8");
    const ast = ts.createSourceFile("film-production.tsx", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    let pollCatch: ts.CatchClause | undefined;
    function visit(node: ts.Node) {
      if (ts.isCatchClause(node) && node.getText(ast).includes("filmPollFailureMessage")) pollCatch = node;
      ts.forEachChild(node, visit);
    }
    visit(ast);
    expect(pollCatch).toBeDefined();
    const writes: string[] = [];
    function collect(node: ts.Node) {
      if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && /^set[A-Z]/.test(node.expression.text)) writes.push(node.expression.text);
      ts.forEachChild(node, collect);
    }
    collect(pollCatch!);
    expect(writes).toEqual(["setPollMessage"]);
    expect(source).toContain('{pollMessage && <p className="film-production-feedback"');
    expect(source).toContain('catch (error) { setMessage(shownError(error,');
  });
});
