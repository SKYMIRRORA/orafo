import { shownError } from "./shown-error";

export type CanvasLogPhase = "began" | "decided" | "accepted" | "refused" | "command" | "outcome" | "ended";
export type CanvasLogLevel = "info" | "warn" | "error";
export type CanvasLogView = "storyboard" | "workflow";
export type CanvasOutcomeStatus = "accepted" | "conflict" | "unknown" | "local";
export type CanvasLogScope = { projectId?: string; nodeId?: string; view?: CanvasLogView; command?: string };
export type CanvasLogFields = Record<string, string | number | boolean | null>;
export type CanvasLogFault = { code: string; shown: string };
export type CanvasLogEvent = {
  seq: number;
  at: number;
  name: string;
  phase: CanvasLogPhase;
  actionId: string;
  level: CanvasLogLevel;
  scope: CanvasLogScope;
  fields: CanvasLogFields;
  fault?: CanvasLogFault;
};
export type CanvasActionStatus = "open" | "refused" | "failed" | "done";
export type CanvasActionSummary = {
  actionId: string;
  name: string;
  status: CanvasActionStatus;
  partial: boolean;
  firstAt: number;
  lastAt: number;
  projectId?: string;
  nodeId?: string;
  command?: string;
};
export type CanvasLogFilter = { nodeId?: string; projectId?: string; name?: string };
export type CanvasLogResult = { ok: true } | { ok: false; reason: string };
export type CanvasLogOpen = { ok: true; actionId: string } | { ok: false; reason: string };
export type CanvasLogBegin = { name: string; scope?: CanvasLogScope; fields?: CanvasLogFields; actionId?: string };
export type CanvasOutcomeInput = { status: CanvasOutcomeStatus; fields?: CanvasLogFields; fault?: CanvasLogFault };
export type CanvasStep = {
  actionId: string;
  decide(fields?: CanvasLogFields): void;
  accept(fields?: CanvasLogFields): void;
  refuse(fault: CanvasLogFault, fields?: CanvasLogFields): void;
  command(input: { command: string; fields?: CanvasLogFields }): void;
  outcome(input: CanvasOutcomeInput): void;
};

export type CanvasLog = {
  readonly dropped: number;
  begin(input: CanvasLogBegin): CanvasLogOpen;
  decide(actionId: string, fields?: CanvasLogFields): CanvasLogResult;
  accept(actionId: string, fields?: CanvasLogFields): CanvasLogResult;
  refuse(actionId: string, fault: CanvasLogFault, fields?: CanvasLogFields): CanvasLogResult;
  command(actionId: string, input: { command: string; fields?: CanvasLogFields }): CanvasLogResult;
  outcome(actionId: string, input: CanvasOutcomeInput): CanvasLogResult;
  end(actionId: string, fields?: CanvasLogFields): CanvasLogResult;
  trace(actionId: string): CanvasLogEvent[];
  failures(filter?: CanvasLogFilter): CanvasLogEvent[];
  actions(filter?: CanvasLogFilter): CanvasActionSummary[];
  export(): { dropped: number; events: CanvasLogEvent[] };
  bind(scope: { projectId?: string; view?: CanvasLogView }): CanvasLog;
};

const NAME = /^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*){0,4}$/;
const ACTION_ID = /^[A-Za-z0-9_-]{1,64}$/;
const SCOPE_ID = /^[A-Za-z0-9_.:-]{1,80}$/;
const FIELD_KEY = /^[a-z][a-zA-Z0-9]{0,31}$/;
const CODE = /^[A-Z][A-Z0-9_]{0,48}$/;
const HAN = /\p{Script=Han}/u;
const BLOCKED = /https:\/\/|http:\/\/|localhost|token=|password|secret|api_key|[a-z]:\\/i;
const FORBIDDEN = new Set(["prompt", "token", "password", "secret", "authorization", "cookie", "apikey", "payload", "body", "data", "file", "message", "text", "caption", "description", "title", "withheld", "status"]);
const OUTCOMES = new Set<CanvasOutcomeStatus>(["accepted", "conflict", "unknown", "local"]);

type Action = {
  name: string;
  scope: CanvasLogScope;
  status: CanvasActionStatus;
  partial: boolean;
  accepted: boolean;
  commanded: boolean;
  outcome: boolean;
  ended: boolean;
  firstAt: number;
  lastAt: number;
};

export class CanvasLogError extends Error {
  readonly reason: string;
  constructor(reason: string) {
    super("画布记录没有写下");
    this.name = "CanvasLogError";
    this.reason = reason;
  }
}

export function createCanvasLog(options: { capacity?: number; now?: () => number; ids?: () => string; sink?: (event: CanvasLogEvent) => void } = {}): CanvasLog {
  const capacity = options.capacity ?? 200;
  if (!Number.isInteger(capacity) || capacity < 1 || capacity > 1000) throw new Error("画布记录容量无效");
  const now = options.now ?? (() => Date.now());
  const ids = options.ids ?? (() => crypto.randomUUID());
  const sink = options.sink;
  let seq = 0;
  let dropped = 0;
  const events: CanvasLogEvent[] = [];
  const actions = new Map<string, Action>();

  function copyScope(scope: CanvasLogScope): CanvasLogScope {
    const next: CanvasLogScope = {};
    if (scope.projectId !== undefined) next.projectId = scope.projectId;
    if (scope.view !== undefined) next.view = scope.view;
    if (scope.nodeId !== undefined) next.nodeId = scope.nodeId;
    if (scope.command !== undefined) next.command = scope.command;
    return next;
  }

  function copyEvent(event: CanvasLogEvent): CanvasLogEvent {
    return { ...event, scope: copyScope(event.scope), fields: { ...event.fields }, ...(event.fault ? { fault: { ...event.fault } } : {}) };
  }

  function readClock(): { ok: true; at: number } | { ok: false; reason: "clock" } {
    try {
      const at = now();
      if (typeof at !== "number" || !Number.isFinite(at)) return { ok: false, reason: "clock" };
      return { ok: true, at };
    } catch {
      return { ok: false, reason: "clock" };
    }
  }

  function push(event: Omit<CanvasLogEvent, "seq" | "at">, at: number) {
    const stored = copyEvent({ ...event, seq: ++seq, at });
    events.push(stored);
    while (events.length > capacity) {
      const old = events.shift();
      if (!old) break;
      dropped += 1;
      if (old.name === "canvas.log") continue;
      const action = actions.get(old.actionId);
      if (!action || old.name !== action.name) continue;
      if (events.some(item => item.actionId === old.actionId && item.name === action.name)) action.partial = true;
      else actions.delete(old.actionId);
    }
    try { sink?.(copyEvent(stored)); } catch { /* the line is already kept */ }
  }

  function reject(reason: string, actionId: string, key?: string): { ok: false; reason: string } {
    const clock = readClock();
    if (clock.ok) {
      const fields: CanvasLogFields = { reason };
      if (key) fields.key = key;
      push({
        name: "canvas.log",
        phase: "refused",
        actionId,
        level: "warn",
        scope: {},
        fields,
        fault: { code: "LOG_REJECTED", shown: "这条画布记录没有写下" },
      }, clock.at);
    }
    return { ok: false, reason };
  }

  function checkScope(scope: CanvasLogScope | undefined): { ok: true; scope: CanvasLogScope } | { ok: false; reason: "scope" } {
    if (scope === undefined) return { ok: true, scope: {} };
    if (scope === null || typeof scope !== "object" || Array.isArray(scope)) return { ok: false, reason: "scope" };
    const next: CanvasLogScope = {};
    if (scope.projectId !== undefined) {
      if (typeof scope.projectId !== "string" || !SCOPE_ID.test(scope.projectId)) return { ok: false, reason: "scope" };
      next.projectId = scope.projectId;
    }
    if (scope.view !== undefined) {
      if (scope.view !== "storyboard" && scope.view !== "workflow") return { ok: false, reason: "scope" };
      next.view = scope.view;
    }
    if (scope.nodeId !== undefined) {
      if (typeof scope.nodeId !== "string" || !SCOPE_ID.test(scope.nodeId)) return { ok: false, reason: "scope" };
      next.nodeId = scope.nodeId;
    }
    if (scope.command !== undefined) {
      if (typeof scope.command !== "string" || !NAME.test(scope.command)) return { ok: false, reason: "scope" };
      next.command = scope.command;
    }
    return { ok: true, scope: next };
  }

  function checkFields(input: CanvasLogFields | undefined): { ok: true; fields: CanvasLogFields } | { ok: false; reason: "fields"; key?: string } {
    if (input === undefined) return { ok: true, fields: {} };
    if (input === null || typeof input !== "object" || Array.isArray(input)) return { ok: false, reason: "fields" };
    const keys = Object.keys(input);
    if (keys.length > 12) return { ok: false, reason: "fields" };
    const fields: CanvasLogFields = {};
    const withheld: string[] = [];
    for (const key of keys) {
      const normalized = key.toLowerCase().replace(/_/g, "");
      if (FORBIDDEN.has(normalized)) return { ok: false, reason: "fields", key: FIELD_KEY.test(key) ? key : "invalid" };
      if (!FIELD_KEY.test(key)) return { ok: false, reason: "fields", key: "invalid" };
      const value = input[key];
      if (typeof value === "string") {
        if (value.length === 0 || value.length > 160 || /[\u0000-\u001f]/.test(value)) return { ok: false, reason: "fields", key };
        if (BLOCKED.test(value)) { withheld.push(key); continue; }
        fields[key] = value;
      } else if (typeof value === "number") {
        if (!Number.isFinite(value)) return { ok: false, reason: "fields", key };
        fields[key] = value;
      } else if (typeof value === "boolean" || value === null) fields[key] = value;
      else return { ok: false, reason: "fields", key };
    }
    if (withheld.length) fields.withheld = withheld.sort().join(",");
    return { ok: true, fields };
  }

  function checkFault(fault: CanvasLogFault | undefined, required: boolean): { ok: true; fault?: CanvasLogFault } | { ok: false; reason: "code" | "shown" | "fault" } {
    if (!fault) return required ? { ok: false, reason: "fault" } : { ok: true };
    if (typeof fault.code !== "string" || !CODE.test(fault.code)) return { ok: false, reason: "code" };
    if (typeof fault.shown !== "string" || fault.shown.length === 0 || fault.shown.length > 160 || !HAN.test(fault.shown) || BLOCKED.test(fault.shown)) return { ok: false, reason: "shown" };
    return { ok: true, fault: { code: fault.code, shown: fault.shown } };
  }

  function load(actionId: string): { ok: true; action: Action } | { ok: false; reason: string } {
    const action = actions.get(actionId);
    if (!action) return reject("unknown-action", actionId);
    if (action.ended) return reject("after-end", actionId);
    return { ok: true, action };
  }

  function stamp(action: Action, at: number, event: Omit<CanvasLogEvent, "seq" | "at" | "scope">) {
    action.lastAt = at;
    push({ ...event, scope: copyScope(action.scope) }, at);
  }

  const api: CanvasLog = {
    get dropped() { return dropped; },
    begin(input) {
      if (!input || input.name === "canvas.log" || typeof input.name !== "string" || !NAME.test(input.name)) return reject("name", "rejected");
      const scope = checkScope(input.scope);
      if (!scope.ok) return reject("scope", "rejected");
      const fields = checkFields(input.fields);
      if (!fields.ok) return reject("fields", "rejected", fields.key);
      let actionId = input.actionId;
      if (actionId !== undefined) {
        if (typeof actionId !== "string" || !ACTION_ID.test(actionId)) return reject("action-id", "rejected");
        if (actions.has(actionId)) return reject("duplicate-begin", actionId);
      } else {
        try { actionId = ids(); } catch { return { ok: false, reason: "action-id" }; }
        if (typeof actionId !== "string" || !ACTION_ID.test(actionId) || actions.has(actionId)) return reject("action-id", "rejected");
      }
      const clock = readClock();
      if (!clock.ok) return clock;
      const action: Action = {
        name: input.name,
        scope: scope.scope,
        status: "open",
        partial: false,
        accepted: false,
        commanded: false,
        outcome: false,
        ended: false,
        firstAt: clock.at,
        lastAt: clock.at,
      };
      actions.set(actionId, action);
      stamp(action, clock.at, { name: input.name, phase: "began", actionId, level: "info", fields: fields.fields });
      return { ok: true, actionId };
    },
    decide(actionId, fields) {
      const loaded = load(actionId);
      if (!loaded.ok) return loaded;
      if (loaded.action.status === "refused") return reject("after-refuse", actionId);
      if (loaded.action.outcome) return reject("after-outcome", actionId);
      const checked = checkFields(fields);
      if (!checked.ok) return reject("fields", actionId, checked.key);
      const clock = readClock();
      if (!clock.ok) return clock;
      stamp(loaded.action, clock.at, { name: loaded.action.name, phase: "decided", actionId, level: "info", fields: checked.fields });
      return { ok: true };
    },
    accept(actionId, fields) {
      const loaded = load(actionId);
      if (!loaded.ok) return loaded;
      if (loaded.action.status === "refused") return reject("after-refuse", actionId);
      if (loaded.action.accepted) return reject("duplicate-accept", actionId);
      if (loaded.action.commanded) return reject("after-command", actionId);
      if (loaded.action.outcome) return reject("after-outcome", actionId);
      const checked = checkFields(fields);
      if (!checked.ok) return reject("fields", actionId, checked.key);
      const clock = readClock();
      if (!clock.ok) return clock;
      loaded.action.accepted = true;
      stamp(loaded.action, clock.at, { name: loaded.action.name, phase: "accepted", actionId, level: "info", fields: checked.fields });
      return { ok: true };
    },
    refuse(actionId, fault, fields) {
      const loaded = load(actionId);
      if (!loaded.ok) return loaded;
      if (loaded.action.status === "refused") return reject("after-refuse", actionId);
      if (loaded.action.accepted) return reject("after-accept", actionId);
      if (loaded.action.commanded) return reject("after-command", actionId);
      if (loaded.action.outcome) return reject("after-outcome", actionId);
      const checked = checkFields(fields);
      if (!checked.ok) return reject("fields", actionId, checked.key);
      const safe = checkFault(fault, true);
      if (!safe.ok) return reject(safe.reason, actionId);
      const clock = readClock();
      if (!clock.ok) return clock;
      loaded.action.status = "refused";
      stamp(loaded.action, clock.at, { name: loaded.action.name, phase: "refused", actionId, level: "warn", fields: checked.fields, fault: safe.fault });
      return { ok: true };
    },
    command(actionId, input) {
      const loaded = load(actionId);
      if (!loaded.ok) return loaded;
      if (loaded.action.status === "refused") return reject("after-refuse", actionId);
      if (loaded.action.commanded) return reject("duplicate-command", actionId);
      if (loaded.action.outcome) return reject("after-outcome", actionId);
      if (!input || typeof input.command !== "string" || !NAME.test(input.command)) return reject("command", actionId);
      const checked = checkFields(input.fields);
      if (!checked.ok) return reject("fields", actionId, checked.key);
      const clock = readClock();
      if (!clock.ok) return clock;
      loaded.action.commanded = true;
      loaded.action.scope = { ...loaded.action.scope, command: input.command };
      stamp(loaded.action, clock.at, { name: loaded.action.name, phase: "command", actionId, level: "info", fields: checked.fields });
      return { ok: true };
    },
    outcome(actionId, input) {
      const loaded = load(actionId);
      if (!loaded.ok) return loaded;
      if (loaded.action.status === "refused") return reject("after-refuse", actionId);
      if (loaded.action.outcome) return reject("duplicate-outcome", actionId);
      if (!input || !OUTCOMES.has(input.status)) return reject("status", actionId);
      if (input.status !== "local" && !loaded.action.commanded) return reject("outcome-without-command", actionId);
      const checked = checkFields(input.fields);
      if (!checked.ok) return reject("fields", actionId, checked.key);
      const safe = checkFault(input.fault, input.status !== "accepted");
      if (!safe.ok) return reject(safe.reason, actionId);
      const clock = readClock();
      if (!clock.ok) return clock;
      loaded.action.outcome = true;
      if (input.status !== "accepted") loaded.action.status = "failed";
      stamp(loaded.action, clock.at, {
        name: loaded.action.name,
        phase: "outcome",
        actionId,
        level: input.status === "accepted" ? "info" : "error",
        fields: { ...checked.fields, status: input.status },
        fault: safe.fault,
      });
      return { ok: true };
    },
    end(actionId, fields) {
      const action = actions.get(actionId);
      if (!action) return reject("unknown-action", actionId);
      if (action.ended) return reject("after-end", actionId);
      const checked = checkFields(fields);
      if (!checked.ok) return reject("fields", actionId, checked.key);
      const clock = readClock();
      if (!clock.ok) return clock;
      action.ended = true;
      if (action.status === "open") action.status = "done";
      stamp(action, clock.at, { name: action.name, phase: "ended", actionId, level: "info", fields: checked.fields });
      return { ok: true };
    },
    trace(actionId) {
      return events.filter(event => event.actionId === actionId && event.name !== "canvas.log").map(copyEvent);
    },
    failures(filter) {
      return events.filter(event => {
        const failed = event.phase === "refused" || (event.phase === "outcome" && event.fields.status !== "accepted");
        if (!failed) return false;
        if (filter?.nodeId && event.scope.nodeId !== filter.nodeId) return false;
        if (filter?.projectId && event.scope.projectId !== filter.projectId) return false;
        if (filter?.name && event.name !== filter.name) return false;
        return true;
      }).map(copyEvent);
    },
    actions(filter) {
      const listed: CanvasActionSummary[] = [];
      for (const [actionId, action] of actions) {
        const summary: CanvasActionSummary = {
          actionId,
          name: action.name,
          status: action.status,
          partial: action.partial,
          firstAt: action.firstAt,
          lastAt: action.lastAt,
        };
        if (action.scope.projectId !== undefined) summary.projectId = action.scope.projectId;
        if (action.scope.nodeId !== undefined) summary.nodeId = action.scope.nodeId;
        if (action.scope.command !== undefined) summary.command = action.scope.command;
        if (filter?.nodeId && summary.nodeId !== filter.nodeId) continue;
        if (filter?.projectId && summary.projectId !== filter.projectId) continue;
        if (filter?.name && summary.name !== filter.name) continue;
        listed.push(summary);
      }
      return listed;
    },
    export() {
      return { dropped, events: events.map(copyEvent) };
    },
    bind(scope) {
      const bound = checkScope(scope);
      if (!bound.ok) throw new Error("画布记录范围无效");
      return {
        get dropped() { return api.dropped; },
        begin: input => api.begin({ ...input, scope: { ...bound.scope, ...input.scope } }),
        decide: (actionId, fields) => api.decide(actionId, fields),
        accept: (actionId, fields) => api.accept(actionId, fields),
        refuse: (actionId, fault, fields) => api.refuse(actionId, fault, fields),
        command: (actionId, input) => api.command(actionId, input),
        outcome: (actionId, input) => api.outcome(actionId, input),
        end: (actionId, fields) => api.end(actionId, fields),
        trace: actionId => api.trace(actionId),
        failures: filter => api.failures(filter),
        actions: filter => api.actions(filter),
        export: () => api.export(),
        bind: more => api.bind({ ...bound.scope, ...more }),
      };
    },
  };
  return api;
}

export function runCanvasAction<T>(log: CanvasLog, input: CanvasLogBegin, run: (step: CanvasStep) => T): T {
  const opened = log.begin(input);
  if (!opened.ok) throw new CanvasLogError(opened.reason);
  const must = (result: CanvasLogResult) => { if (!result.ok) throw new CanvasLogError(result.reason); };
  const step: CanvasStep = {
    actionId: opened.actionId,
    decide: fields => must(log.decide(opened.actionId, fields)),
    accept: fields => must(log.accept(opened.actionId, fields)),
    refuse: (fault, fields) => must(log.refuse(opened.actionId, fault, fields)),
    command: body => must(log.command(opened.actionId, body)),
    outcome: body => must(log.outcome(opened.actionId, body)),
  };
  let thrown = false;
  try {
    return run(step);
  } catch (error) {
    thrown = true;
    if (!(error instanceof CanvasLogError)) {
      const settled = log.trace(opened.actionId).some(event => event.phase === "refused" || event.phase === "outcome");
      if (!settled) {
        const recorded = log.outcome(opened.actionId, { status: "local", fault: { code: "LOCAL", shown: shownError(error, "请再试一次") } });
        if (!recorded.ok) throw new CanvasLogError(recorded.reason);
      }
    }
    throw error;
  } finally {
    const closed = log.end(opened.actionId);
    if (!closed.ok && !thrown) throw new CanvasLogError(closed.reason);
  }
}
