export type DirectorSettings = { browserNotifications: boolean; notificationSound: boolean };
export type DirectorNotificationPermission = NotificationPermission | "unsupported";
export type DirectorNotice = { key: string; title: string; body: string };

const SETTINGS_KEY = "orafo:director-settings:v1";
const NOTIFIED_KEY = "orafo:director-notifications:v1";
const DEFAULTS: DirectorSettings = { browserNotifications: false, notificationSound: false };
const listeners = new Set<() => void>();
const notified = new Set<string>();
let snapshot = DEFAULTS;
let volatile: { diskValue: string | null | undefined } | null = null;
let listeningWindow: Window | null = null;
let audio: AudioContext | null = null;
let permissionRequest: Promise<DirectorNotificationPermission> | null = null;

function sanitized(value: unknown): DirectorSettings {
  if (!value || typeof value !== "object" || Array.isArray(value)) return DEFAULTS;
  const raw = value as Record<string, unknown>;
  return { browserNotifications: raw.browserNotifications === true, notificationSound: raw.notificationSound === true };
}

function decoded(raw: string | null): DirectorSettings {
  if (!raw || raw.length > 4096) return DEFAULTS;
  try {
    const value = JSON.parse(raw);
    return value?.version === 1 ? sanitized(value) : DEFAULTS;
  } catch { return DEFAULTS; }
}

function diskValue(): string | null | undefined {
  try { return globalThis.localStorage.getItem(SETTINGS_KEY); } catch { return undefined; }
}

function setSnapshot(next: DirectorSettings) {
  if (snapshot.browserNotifications !== next.browserNotifications || snapshot.notificationSound !== next.notificationSound) snapshot = next;
}

function emit() {
  for (const listener of [...listeners]) {
    try { listener(); } catch { /* A closed view must not interrupt other subscribers. */ }
  }
}

// A stable snapshot also works as useSyncExternalStore's getSnapshot function.
// Reads never request permissions or initialize audio.
export function readDirectorSettings(): DirectorSettings {
  const raw = diskValue();
  if (raw === undefined || volatile && raw === volatile.diskValue) return snapshot;
  volatile = null;
  setSnapshot(decoded(raw));
  return snapshot;
}

export function saveDirectorSettings(prefs: DirectorSettings): boolean {
  const previousDisk = diskValue();
  const next = sanitized(prefs);
  setSnapshot(next);
  let saved = false;
  try {
    globalThis.localStorage.setItem(SETTINGS_KEY, JSON.stringify({ version: 1, ...next }));
    volatile = null;
    saved = true;
  } catch {
    // Keep the choice usable in this tab even when private browsing or quota
    // prevents persistence. The caller can explain that it will not survive reload.
    volatile = { diskValue: previousDisk };
  }
  emit();
  return saved;
}

function storageChanged(event: StorageEvent) {
  if (event.key !== SETTINGS_KEY && event.key !== null) return;
  volatile = null;
  setSnapshot(decoded(event.key === null ? null : event.newValue));
  emit();
}

export function subscribeDirectorSettings(listener: () => void): () => void {
  listeners.add(listener);
  if (!listeningWindow && typeof window !== "undefined") {
    listeningWindow = window;
    listeningWindow.addEventListener("storage", storageChanged);
  }
  return () => {
    listeners.delete(listener);
    if (!listeners.size && listeningWindow) {
      listeningWindow.removeEventListener("storage", storageChanged);
      listeningWindow = null;
    }
  };
}

function notificationApi(): typeof Notification | undefined {
  try { return typeof globalThis.Notification === "function" ? globalThis.Notification : undefined; } catch { return undefined; }
}

export function getDirectorNotificationPermission(): DirectorNotificationPermission {
  const api = notificationApi();
  try {
    const permission = api?.permission;
    return permission === "granted" || permission === "denied" || permission === "default" ? permission : "unsupported";
  } catch { return "unsupported"; }
}

// Call only from the browser-notification switch's explicit click handler.
export async function requestDirectorNotifications(): Promise<DirectorNotificationPermission> {
  if (permissionRequest) return permissionRequest;
  const pending = (async (): Promise<DirectorNotificationPermission> => {
    const api = notificationApi();
    let permission = getDirectorNotificationPermission();
    if (!api || permission === "unsupported") permission = "unsupported";
    else if (permission === "default") {
      try { permission = await api.requestPermission(); } catch { permission = getDirectorNotificationPermission(); }
    }
    if (permission === "granted") saveDirectorSettings({ ...readDirectorSettings(), browserNotifications: true });
    else saveDirectorSettings({ browserNotifications: false, notificationSound: false });
    return permission === "granted" || permission === "denied" || permission === "default" ? permission : "unsupported";
  })();
  permissionRequest = pending;
  try { return await pending; } finally { permissionRequest = null; }
}

function playTone(): boolean {
  if (!audio || audio.state !== "running") return false;
  try {
    const context = audio;
    const oscillator = context.createOscillator();
    const gain = context.createGain();
    const now = context.currentTime;
    oscillator.type = "sine";
    oscillator.frequency.setValueAtTime(660, now);
    oscillator.frequency.exponentialRampToValueAtTime(880, now + .18);
    gain.gain.setValueAtTime(.0001, now);
    gain.gain.exponentialRampToValueAtTime(.035, now + .025);
    gain.gain.exponentialRampToValueAtTime(.0001, now + .25);
    oscillator.connect(gain);
    gain.connect(context.destination);
    oscillator.onended = () => { oscillator.disconnect(); gain.disconnect(); };
    oscillator.start(now);
    oscillator.stop(now + .27);
    return true;
  } catch { return false; }
}

// This function is the only place that creates or resumes audio. Its caller
// must be a user gesture; a background run completion never unlocks playback.
export async function prepareDirectorSound(preview = true): Promise<boolean> {
  if (!readDirectorSettings().browserNotifications || getDirectorNotificationPermission() !== "granted") return false;
  try {
    if (!audio || audio.state === "closed") {
      const Audio = globalThis.AudioContext ?? (globalThis as typeof globalThis & { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
      if (!Audio) return false;
      audio = new Audio();
    }
    if (audio.state === "suspended") await audio.resume();
    return preview ? playTone() : audio.state === "running";
  } catch { return false; }
}

function knownNotification(key: string): boolean {
  if (notified.has(key)) return true;
  try {
    const raw = globalThis.sessionStorage.getItem(NOTIFIED_KEY);
    if (raw && raw.length <= 300_000) {
      const values: unknown = JSON.parse(raw);
      if (Array.isArray(values)) for (const value of values.slice(-500)) if (typeof value === "string" && value.length <= 500) notified.add(value);
    }
  } catch { /* In-memory deduplication still works without storage. */ }
  return notified.has(key);
}

function rememberNotification(key: string) {
  notified.add(key);
  try { globalThis.sessionStorage.setItem(NOTIFIED_KEY, JSON.stringify([...notified].slice(-500))); } catch { /* This tab still remembers the notification. */ }
}

const noticeText = (value: string, limit: number) => value.replace(/[\u0000-\u001f\u007f]/g, " ").trim().slice(0, limit);

// Callers provide only a generic outcome and project title, never prompts,
// scripts, provider errors, or model replies to the operating-system notification.
export function notifyDirector(notice: DirectorNotice): boolean {
  const prefs = readDirectorSettings();
  const api = notificationApi();
  if (!prefs.browserNotifications || getDirectorNotificationPermission() !== "granted" || !api || !notice.key || notice.key.length > 500 || knownNotification(notice.key)) return false;
  try {
    new api(noticeText(notice.title, 120) || "创作动态", { body: noticeText(notice.body, 300), tag: notice.key, silent: true });
    rememberNotification(notice.key);
    if (prefs.notificationSound) playTone();
    return true;
  } catch { return false; }
}
