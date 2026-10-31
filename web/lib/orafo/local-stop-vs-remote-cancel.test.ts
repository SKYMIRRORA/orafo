import { describe, expect, it } from "vitest";
import {
  LOCAL_STOP_WAITING_MESSAGE,
  REMOTE_CANCEL_MESSAGE,
  classifyWaitEnd,
  isLocalStopWaiting,
  isRemoteCancel,
  localStopWaitingError,
  remoteCancelError,
} from "./local-stop-vs-remote-cancel";

describe("local-stop-vs-remote-cancel", () => {
  it("classifies signal abort as local stop-waiting, not remote cancel", () => {
    expect(classifyWaitEnd({ signalAborted: true })).toEqual({
      kind: "local_stop_waiting",
      message: LOCAL_STOP_WAITING_MESSAGE,
    });
    expect(isLocalStopWaiting({ signalAborted: true })).toBe(true);
    expect(isRemoteCancel({ signalAborted: true })).toBe(false);
  });

  it("does not upgrade local stop-waiting to remote cancel when run later shows cancelled", () => {
    const obs = { signalAborted: true, runState: "cancelled" as const };
    expect(classifyWaitEnd(obs).kind).toBe("local_stop_waiting");
    expect(classifyWaitEnd(obs).message).toBe(LOCAL_STOP_WAITING_MESSAGE);
    expect(isRemoteCancel(obs)).toBe(false);
  });

  it("classifies server cancelled state without local abort as remote cancel", () => {
    expect(classifyWaitEnd({ runState: "cancelled" })).toEqual({
      kind: "remote_cancel",
      message: REMOTE_CANCEL_MESSAGE,
    });
    expect(isRemoteCancel({ runState: "cancelled" })).toBe(true);
    expect(isLocalStopWaiting({ runState: "cancelled" })).toBe(false);
  });

  it("returns null kind for running / succeeded / absent state without abort", () => {
    expect(classifyWaitEnd({ runState: "running" })).toEqual({ kind: null, message: null });
    expect(classifyWaitEnd({ runState: "succeeded" })).toEqual({ kind: null, message: null });
    expect(classifyWaitEnd({})).toEqual({ kind: null, message: null });
  });

  it("factory errors use distinct copy and AbortError name", () => {
    const local = localStopWaitingError();
    const remote = remoteCancelError();
    expect(local).toMatchObject({ name: "AbortError", message: LOCAL_STOP_WAITING_MESSAGE });
    expect(remote).toMatchObject({ name: "AbortError", message: REMOTE_CANCEL_MESSAGE });
    expect(local.message).not.toBe(remote.message);
    expect(local.message).not.toContain("已取消");
    expect(remote.message).toContain("服务端取消");
  });

  it("keeps local and remote messages honestly distinct", () => {
    expect(LOCAL_STOP_WAITING_MESSAGE).toContain("停止等待");
    expect(LOCAL_STOP_WAITING_MESSAGE).toContain("没有取消");
    expect(REMOTE_CANCEL_MESSAGE).toContain("已取消");
    expect(REMOTE_CANCEL_MESSAGE).toContain("不是仅停止本地等待");
    expect(LOCAL_STOP_WAITING_MESSAGE).not.toBe(REMOTE_CANCEL_MESSAGE);
  });
});
