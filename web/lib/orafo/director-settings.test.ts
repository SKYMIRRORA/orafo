import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RunRow } from "./runtime";
import { createElement } from 'react';
import { renderToString } from 'react-dom/server';

vi.mock("./runtime", () => ({ listRuns: vi.fn() }));

const SETTINGS_KEY = "orafo:director-settings:v1";
const NOTIFIED_KEY = "orafo:director-notifications:v1";
const preferences = (browserNotifications = true, notificationSound = false) => ({ browserNotifications, notificationSound });

function storage() {
  const values = new Map<string, string>();
  return { getItem: vi.fn((key: string) => values.get(key) ?? null), setItem: vi.fn((key: string, value: string) => { values.set(key, value); }), values };
}

function browserNotifications(permission: NotificationPermission = "granted") {
  const deliveries: { title: string; options?: NotificationOptions }[] = [];
  const construct = vi.fn((title: string, options?: NotificationOptions) => { deliveries.push({ title, options }); });
  const requestPermission = vi.fn(async (): Promise<NotificationPermission> => permission);
  const api = class {
    static permission = permission;
    static requestPermission = requestPermission;
    constructor(title: string, options?: NotificationOptions) { construct(title, options); }
  };
  vi.stubGlobal("Notification", api);
  return { api, deliveries, construct, requestPermission };
}

function browserAudio() {
  const starts = vi.fn();
  const resume = vi.fn(async () => { context.state = "running"; });
  const context = { state: "suspended", currentTime: 1, destination: {}, resume,
    createOscillator: vi.fn(() => ({ type: "", frequency: { setValueAtTime: vi.fn(), exponentialRampToValueAtTime: vi.fn() }, connect: vi.fn(), disconnect: vi.fn(), start: starts, stop: vi.fn(), onended: null })),
    createGain: vi.fn(() => ({ gain: { setValueAtTime: vi.fn(), exponentialRampToValueAtTime: vi.fn() }, connect: vi.fn(), disconnect: vi.fn() })),
  };
  const create = vi.fn(() => context);
  vi.stubGlobal("AudioContext", class { constructor() { return create(); } });
  return { create, context, starts, resume };
}

async function moduleWithPrefs(prefs = preferences()) {
  const settings = await import("./director-settings");
  settings.saveDirectorSettings(prefs);
  return settings;
}

describe("director settings and notifications", () => {
  beforeEach(() => {
    vi.resetModules();
    vi.stubGlobal("localStorage", storage());
    vi.stubGlobal("sessionStorage", storage());
    vi.stubGlobal("window", new EventTarget());
    vi.stubGlobal("Notification", undefined);
    vi.stubGlobal("AudioContext", undefined);
  });
  afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); vi.clearAllMocks(); });

  it('does not query browser permission for an inactive watcher, and rereads real changes when enabled', async () => {
    const settings = await moduleWithPrefs(preferences(false));
    const api = browserNotifications('granted').api;
    let actual: NotificationPermission = 'granted';
    const permission = vi.fn(() => actual);
    Object.defineProperty(api, 'permission', { configurable: true, get: permission });
    const { useDirectorNotifications } = await import('./use-director-notifications');
    function Watcher({enabled}:{enabled:boolean}) { useDirectorNotifications({projectId:'project',branchId:'branch',projectTitle:'title',enabled}); return null; }
    renderToString(createElement(Watcher,{enabled:false}));renderToString(createElement(Watcher,{enabled:true}));
    expect(permission).not.toHaveBeenCalled();
    settings.saveDirectorSettings(preferences(true));renderToString(createElement(Watcher,{enabled:true}));expect(permission).toHaveReturnedWith('granted');
    actual='denied';renderToString(createElement(Watcher,{enabled:true}));expect(permission).toHaveLastReturnedWith('denied');
    permission.mockClear();renderToString(createElement(Watcher,{enabled:false}));expect(permission).not.toHaveBeenCalled();
  });

  it("defaults safely without Notification, storage, permissions or audio side effects", async () => {
    vi.stubGlobal("localStorage", undefined);
    const settings = await import("./director-settings");
    expect(settings.readDirectorSettings()).toEqual(preferences(false));
    expect(settings.readDirectorSettings()).toBe(settings.readDirectorSettings());
    expect(settings.getDirectorNotificationPermission()).toBe("unsupported");
    expect(await settings.requestDirectorNotifications()).toBe("unsupported");
    expect(settings.notifyDirector({ key: "run", title: "创作已完成", body: "任务已完成" })).toBe(false);
    expect(await settings.prepareDirectorSound()).toBe(false);
  });

  it.each(["{broken", "[]", '{"version":2,"browserNotifications":true}', '{"version":1,"browserNotifications":"yes","notificationSound":1}'])('rejects malformed or unsupported saved preferences %s', async raw => {
    localStorage.setItem(SETTINGS_KEY, raw);
    const settings = await import("./director-settings");
    expect(settings.readDirectorSettings()).toEqual(preferences(false));
  });

  it("saves sanitized preferences and keeps a stable external-store snapshot", async () => {
    const settings = await import("./director-settings");
    const listener = vi.fn();
    const unsubscribe = settings.subscribeDirectorSettings(listener);
    try {
      expect(settings.saveDirectorSettings(preferences())).toBe(true);
      const snapshot = settings.readDirectorSettings();
      expect(snapshot).toEqual(preferences());
      expect(settings.readDirectorSettings()).toBe(snapshot);
      expect(JSON.parse(localStorage.getItem(SETTINGS_KEY)!)).toEqual({ version: 1, ...preferences() });
      expect(listener).toHaveBeenCalledOnce();
    } finally { unsubscribe(); }
  });

  it("keeps an in-tab choice usable when writing storage fails", async () => {
    const disk = storage();
    disk.setItem.mockImplementation(() => { throw new Error("quota"); });
    vi.stubGlobal("localStorage", disk);
    const settings = await import("./director-settings");
    expect(settings.saveDirectorSettings(preferences(true, true))).toBe(false);
    expect(settings.readDirectorSettings()).toEqual(preferences(true, true));
    disk.getItem.mockImplementation(() => { throw new Error("private"); });
    expect(settings.readDirectorSettings()).toEqual(preferences(true, true));
  });

  it("updates subscribed tabs on storage changes and clear while ignoring other keys", async () => {
    const settings = await moduleWithPrefs();
    const listener = vi.fn();
    const unsubscribe = settings.subscribeDirectorSettings(listener);
    const emitStorage = (key: string | null, newValue: string | null) => {
      const event = new Event("storage");
      Object.assign(event, { key, newValue });
      window.dispatchEvent(event);
    };
    try {
      emitStorage("other", "anything");
      expect(listener).not.toHaveBeenCalled();
      localStorage.setItem(SETTINGS_KEY, JSON.stringify({ version: 1, ...preferences(true, true) }));
      emitStorage(SETTINGS_KEY, localStorage.getItem(SETTINGS_KEY));
      expect(settings.readDirectorSettings()).toEqual(preferences(true, true));
      expect(listener).toHaveBeenCalledOnce();
      localStorage.setItem(SETTINGS_KEY, "");
      emitStorage(null, null);
      expect(settings.readDirectorSettings()).toEqual(preferences(false));
      expect(listener).toHaveBeenCalledTimes(2);
    } finally { unsubscribe(); }
  });

  it("requests permission only explicitly and coalesces rapid enable requests", async () => {
    const browser = browserNotifications("default");
    let resolve!: (value: NotificationPermission) => void;
    browser.requestPermission.mockImplementation(() => new Promise(done => { resolve = done; }));
    const settings = await import("./director-settings");
    settings.readDirectorSettings();
    settings.saveDirectorSettings(preferences(false));
    expect(browser.requestPermission).not.toHaveBeenCalled();
    const first = settings.requestDirectorNotifications();
    const second = settings.requestDirectorNotifications();
    expect(browser.requestPermission).toHaveBeenCalledOnce();
    browser.api.permission = "granted";
    resolve("granted");
    expect(await first).toBe("granted");
    expect(await second).toBe("granted");
    expect(settings.readDirectorSettings().browserNotifications).toBe(true);
    expect(await settings.requestDirectorNotifications()).toBe("granted");
    expect(browser.requestPermission).toHaveBeenCalledOnce();
  });

  it.each(["denied", "default"] as const)("does not enable or notify when permission resolves %s", async result => {
    const browser = browserNotifications("default");
    browser.requestPermission.mockResolvedValue(result);
    const settings = await import("./director-settings");
    expect(await settings.requestDirectorNotifications()).toBe(result);
    expect(settings.readDirectorSettings().browserNotifications).toBe(false);
    expect(settings.notifyDirector({ key: "run", title: "创作已完成", body: "任务已完成" })).toBe(false);
    expect(browser.construct).not.toHaveBeenCalled();
  });

  it("handles rejected permission requests and already-denied permission without repeated prompts", async () => {
    const browser = browserNotifications("default");
    browser.requestPermission.mockRejectedValue(new Error("blocked"));
    const settings = await import("./director-settings");
    expect(await settings.requestDirectorNotifications()).toBe("default");
    browser.api.permission = "denied";
    expect(await settings.requestDirectorNotifications()).toBe("denied");
    expect(browser.requestPermission).toHaveBeenCalledOnce();
  });

  it.each(["denied", "default", "unsupported"] as const)("clears an earlier grant intent only after an explicit enable request resolves %s", async permission => {
    const browser = browserNotifications();
    const settings = await moduleWithPrefs(preferences(true, true));
    if (permission === "unsupported") vi.stubGlobal("Notification", undefined);
    else {
      browser.api.permission = permission;
      browser.requestPermission.mockResolvedValue(permission);
    }
    // Passive permission reads never change the user's saved choice.
    expect(settings.getDirectorNotificationPermission()).toBe(permission);
    expect(settings.readDirectorSettings()).toEqual(preferences(true, true));
    expect(await settings.requestDirectorNotifications()).toBe(permission);
    expect(settings.readDirectorSettings()).toEqual(preferences(false, false));
    expect(JSON.parse(localStorage.getItem(SETTINGS_KEY)!)).toEqual({ version: 1, ...preferences(false, false) });
  });

  it("deduplicates successful OS delivery across module reloads in this tab", async () => {
    const browser = browserNotifications();
    let settings = await moduleWithPrefs();
    const notice = { key: "project:run:succeeded", title: "创作已完成", body: "项目 · 任务已完成，回到工作台查看。" };
    expect(settings.notifyDirector(notice)).toBe(true);
    expect(settings.notifyDirector(notice)).toBe(false);
    vi.resetModules();
    settings = await import("./director-settings");
    expect(settings.notifyDirector(notice)).toBe(false);
    expect(browser.construct).toHaveBeenCalledOnce();
    expect(browser.deliveries[0].options).toMatchObject({ tag: notice.key, silent: true, body: notice.body });
    expect(JSON.parse(sessionStorage.getItem(NOTIFIED_KEY)!)).toEqual([notice.key]);
  });

  it("catches OS delivery failures without marking the undelivered notification as sent", async () => {
    const browser = browserNotifications();
    browser.construct.mockImplementationOnce(() => { throw new Error("OS unavailable"); });
    const settings = await moduleWithPrefs();
    const notice = { key: "retry", title: "创作已完成", body: "任务已完成" };
    expect(settings.notifyDirector(notice)).toBe(false);
    expect(settings.notifyDirector(notice)).toBe(true);
    expect(settings.notifyDirector(notice)).toBe(false);
  });

  it("deduplicates in memory when session storage is blocked and respects revoked permission", async () => {
    const browser = browserNotifications();
    vi.stubGlobal("sessionStorage", { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } });
    const settings = await moduleWithPrefs();
    const notice = { key: "memory", title: "创作已完成", body: "任务已完成" };
    expect(settings.notifyDirector(notice)).toBe(true);
    expect(settings.notifyDirector(notice)).toBe(false);
    browser.api.permission = "denied";
    expect(settings.notifyDirector({ ...notice, key: "revoked" })).toBe(false);
    expect(browser.construct).toHaveBeenCalledOnce();
  });

  it("unlocks audio only through the gesture API and supports a silent unlock after reload", async () => {
    browserNotifications();
    const sound = browserAudio();
    const settings = await moduleWithPrefs(preferences(true, true));
    expect(settings.notifyDirector({ key: "before-unlock", title: "创作已完成", body: "任务已完成" })).toBe(true);
    expect(sound.create).not.toHaveBeenCalled();
    expect(await settings.prepareDirectorSound(false)).toBe(true);
    expect(sound.create).toHaveBeenCalledOnce();
    expect(sound.resume).toHaveBeenCalledOnce();
    expect(sound.starts).not.toHaveBeenCalled();
    expect(settings.notifyDirector({ key: "after-unlock", title: "创作已完成", body: "任务已完成" })).toBe(true);
    expect(sound.starts).toHaveBeenCalledOnce();
    expect(await settings.prepareDirectorSound()).toBe(true);
    expect(sound.starts).toHaveBeenCalledTimes(2);
    expect(sound.create).toHaveBeenCalledOnce();
    settings.saveDirectorSettings(preferences(true, false));
    expect(settings.notifyDirector({ key: "sound-off", title: "创作已完成", body: "任务已完成" })).toBe(true);
    expect(sound.starts).toHaveBeenCalledTimes(2);
  });

  it("never unlocks sound while browser notifications are off or denied and handles unsupported audio", async () => {
    const browser = browserNotifications();
    const sound = browserAudio();
    const settings = await moduleWithPrefs(preferences(false, true));
    expect(await settings.prepareDirectorSound()).toBe(false);
    settings.saveDirectorSettings(preferences(true, true));
    browser.api.permission = "denied";
    expect(await settings.prepareDirectorSound()).toBe(false);
    expect(sound.create).not.toHaveBeenCalled();
    browser.api.permission = "granted";
    vi.stubGlobal("AudioContext", undefined);
    expect(await settings.prepareDirectorSound()).toBe(false);
  });
});

const row = (id: string, state: string, scope = { projectId: "project", branchId: "branch" }, modality = "image"): RunRow => ({ id, state, modality, scope, planRevision: 1, goal: "PRIVATE PROMPT MUST NEVER APPEAR", reason: "PRIVATE PROVIDER ERROR", result: { text: "PRIVATE MODEL REPLY" }, createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" });

describe("director run completion watcher", () => {
  beforeEach(() => { vi.resetModules(); vi.useFakeTimers(); });
  afterEach(() => { vi.useRealTimers(); vi.clearAllMocks(); });

  it("silently baselines history and emits only actually observed active outcomes once", async () => {
    const { createDirectorCompletionDetector } = await import("./use-director-notifications");
    const detector = createDirectorCompletionDetector("project", "branch");
    expect(detector.observe([row("old", "succeeded"), row("working", "running"), row("unknown", "waiting_external"), row("cancel", "queued")])).toEqual([]);
    expect(detector.observe([row("old", "succeeded"), row("working", "succeeded"), row("fast-unobserved", "succeeded"), row("unknown", "succeeded"), row("cancel", "cancelled")])).toEqual([{ id: "working", state: "succeeded", modality: "image" }]);
    expect(detector.observe([row("working", "succeeded"), row("fast-unobserved", "succeeded")])).toEqual([]);
    expect(detector.observe([row("failed", "queued", undefined, "video"), row("interrupted", "running", undefined, "text")])).toEqual([]);
    expect(detector.observe([row("failed", "failed", undefined, "video"), row("interrupted", "interrupted", undefined, "text")])).toEqual([{ id: "failed", state: "failed", modality: "video" }, { id: "interrupted", state: "interrupted", modality: "text" }]);
  });

  it("filters foreign projects, branches, missing scopes and unsupported modalities", async () => {
    const { createDirectorCompletionDetector } = await import("./use-director-notifications");
    const detector = createDirectorCompletionDetector("project", "branch");
    detector.observe([row("foreign-project", "running", { projectId: "other", branchId: "branch" }), row("foreign-branch", "running", { projectId: "project", branchId: "other" }), row("foreign-modality", "running", undefined, "unknown"), row("missing-branch", "running", { projectId: "project", branchId: "" }), row("valid", "running", undefined, "audio")]);
    expect(detector.observe([row("foreign-project", "succeeded"), row("foreign-branch", "succeeded"), row("foreign-modality", "succeeded"), row("missing-branch", "succeeded"), row("valid", "succeeded", undefined, "audio")])).toEqual([{ id: "valid", state: "succeeded", modality: "audio" }]);
  });

  it("reports newly created fast terminal tasks after baseline without reviving old or unknown-first history", async () => {
    const startedAt = Date.parse("2026-10-18T05:00:00Z");
    vi.setSystemTime(startedAt);
    const { createDirectorCompletionDetector } = await import("./use-director-notifications");
    const detector = createDirectorCompletionDetector("project", "branch", startedAt);
    const fresh = (id: string, state: string, createdAt: string | undefined = new Date(startedAt + 1000).toISOString()) => ({ ...row(id, state, undefined, "text"), createdAt });
    expect(detector.observe([fresh("initial-fast", "succeeded", new Date(startedAt).toISOString()), fresh("unknown-first", "waiting_external")])).toEqual([]);
    vi.setSystemTime(startedAt + 5000);
    expect(detector.observe([
      fresh("initial-fast", "succeeded"), fresh("unknown-first", "succeeded"),
      fresh("new-fast", "succeeded"), fresh("new-failure", "failed"), fresh("new-interrupted", "interrupted"), fresh("cancelled", "cancelled"),
      fresh("old-unseen", "succeeded", new Date(startedAt - 1).toISOString()),
      fresh("malformed", "succeeded", "not-a-date"), { ...fresh("missing-date", "succeeded"), createdAt: undefined },
      fresh("future", "succeeded", new Date(Date.now() + 30_001).toISOString()),
    ])).toEqual([
      { id: "new-fast", modality: "text", state: "succeeded" },
      { id: "new-failure", modality: "text", state: "failed" },
      { id: "new-interrupted", modality: "text", state: "interrupted" },
    ]);
    expect(detector.observe([fresh("new-fast", "succeeded"), fresh("old-unseen", "succeeded"), fresh("malformed", "succeeded")])).toEqual([]);
  });

  it("reports actual speech-runtime completion after observing its active run while keeping old speech history silent", async () => {
    const { createDirectorCompletionDetector, startDirectorRunWatcher } = await import("./use-director-notifications");
    const detector = createDirectorCompletionDetector("project", "branch");
    expect(detector.observe([row("old-speech", "succeeded", undefined, "speech"), row("new-speech", "queued", undefined, "speech")])).toEqual([]);
    expect(detector.observe([row("old-speech", "succeeded", undefined, "speech"), row("new-speech", "succeeded", undefined, "speech")])).toEqual([{ id: "new-speech", modality: "speech", state: "succeeded" }]);
    expect(detector.observe([row("new-speech", "succeeded", undefined, "speech")])).toEqual([]);
    const list = vi.fn().mockResolvedValueOnce([row("speech", "running", undefined, "speech")]).mockResolvedValue([row("speech", "succeeded", undefined, "speech")]);
    const notify = vi.fn(() => true);
    const stop = startDirectorRunWatcher({ projectId: "project", branchId: "branch", projectTitle: "配音项目" }, { list, notify, allowed: () => true });
    try {
      await vi.advanceTimersByTimeAsync(5000);
      expect(notify).toHaveBeenCalledExactlyOnceWith({ key: "project:branch:speech:succeeded", title: "创作已完成", body: "配音项目 · 任务已完成，回到工作台查看。" });
      expect(JSON.stringify(notify.mock.calls)).not.toContain("PRIVATE");
    } finally { stop(); }
  });

  it("treats unknown and polling errors as no outcome, then reports a known final result", async () => {
    const { startDirectorRunWatcher } = await import("./use-director-notifications");
    const list = vi.fn().mockRejectedValueOnce(new Error("network"))
      .mockResolvedValueOnce([row("old", "succeeded"), row("new", "running")])
      .mockResolvedValueOnce([row("new", "waiting_external")])
      .mockResolvedValue([row("new", "failed")]);
    const notify = vi.fn(() => true);
    const stop = startDirectorRunWatcher({ projectId: "project", branchId: "branch", projectTitle: "测试项目" }, { list, notify, allowed: () => true });
    try {
      await vi.advanceTimersByTimeAsync(15_000);
      expect(list).toHaveBeenCalledWith("project", "branch");
      expect(notify).toHaveBeenCalledExactlyOnceWith({ key: "project:branch:new:failed", title: "创作需要处理", body: "测试项目 · 有任务需要处理，回到工作台查看。" });
      expect(JSON.stringify(notify.mock.calls)).not.toMatch(/PRIVATE/);
      await vi.advanceTimersByTimeAsync(5000);
      expect(notify).toHaveBeenCalledOnce();
    } finally { stop(); }
  });

  it("does not overlap reads and drops an in-flight result after project cleanup", async () => {
    const { startDirectorRunWatcher } = await import("./use-director-notifications");
    let resolve!: (rows: RunRow[]) => void;
    const list = vi.fn().mockResolvedValueOnce([row("work", "running")]).mockImplementation(() => new Promise<RunRow[]>(done => { resolve = done; }));
    const notify = vi.fn(() => true);
    const stop = startDirectorRunWatcher({ projectId: "project", branchId: "branch", projectTitle: "项目" }, { list, notify, allowed: () => true });
    await vi.advanceTimersByTimeAsync(5000);
    expect(list).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(list).toHaveBeenCalledTimes(2);
    stop();
    resolve([row("work", "succeeded")]);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(notify).not.toHaveBeenCalled();
    expect(list).toHaveBeenCalledTimes(2);
  });

  it("never polls when disabled or ungranted and stops when permission is revoked", async () => {
    const { startDirectorRunWatcher } = await import("./use-director-notifications");
    const list = vi.fn().mockResolvedValue([row("work", "running")]);
    const notify = vi.fn(() => true);
    let allowed = false;
    const stopDisabled = startDirectorRunWatcher({ projectId: "project", branchId: "branch", projectTitle: "项目" }, { list, notify, allowed: () => allowed });
    await vi.advanceTimersByTimeAsync(20_000);
    expect(list).not.toHaveBeenCalled();
    stopDisabled();
    allowed = true;
    const stop = startDirectorRunWatcher({ projectId: "project", branchId: "branch", projectTitle: "项目" }, { list, notify, allowed: () => allowed });
    await vi.advanceTimersByTimeAsync(0);
    allowed = false;
    await vi.advanceTimersByTimeAsync(20_000);
    expect(list).toHaveBeenCalledOnce();
    expect(notify).not.toHaveBeenCalled();
    stop();
  });
});
