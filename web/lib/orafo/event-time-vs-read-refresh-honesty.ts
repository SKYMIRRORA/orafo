/**
 * A22-N05 — 事件时间不被读取/刷新时间代填（thin honesty）。
 *
 * Orthogonal axes for activity / history / bot events / creation-process consumers:
 * - event_*:     occurrence / creation wall-clock of the event itself
 *                (occurredAt, event createdAt, ProcessStep.time from occurred_at)
 * - read_*:      read / refresh / fetch / watermark of the observer
 *                (fetchedAt, refreshedAt, readAt, asOf, Date.now / "now")
 *
 * Missing event time → honest unknown/missing. NEVER fill from read/refresh/fetch/now.
 * Coverage.asOf is a read watermark, never an event occurrence time.
 *
 * Does not change payment / G-04 / Decision / GPU, or invent occurredAt.
 */
export const EVENT_TIME_VS_READ_REFRESH_ATTR =
  'data-event-time-vs-read-refresh' as const;

/** Honest missing label — never substitute a fabricated clock. */
export const EVENT_TIME_MISSING_LABEL = '时间未记录' as const;

/** Read / refresh watermark label — distinct from event occurrence. */
export const READ_WATERMARK_LABEL_PREFIX = '读取截至' as const;

/** Event / occurrence axis — never derived from read/refresh/fetch alone. */
export type EventOccurrenceState =
  | 'event_time_known'
  | 'event_time_missing'
  | 'event_time_invalid';

/** Read / refresh / fetch observer axis — never presented as event occurrence. */
export type ReadRefreshState =
  | 'read_none'
  | 'read_present'
  | 'read_unknown';

/** Honesty outcomes when axes are assessed together. */
export type EventTimeVsReadRefreshOutcome =
  | 'orthogonal_ok'
  | 'read_as_event_time'
  | 'event_time_missing_honest'
  | 'not_assessable';

export type EventTimeVsReadRefreshAxes = {
  event: EventOccurrenceState;
  read: ReadRefreshState;
  outcome: EventTimeVsReadRefreshOutcome;
  /** Parsed event ms when known; undefined when missing/invalid — never Date.now() stand-in. */
  eventMs: number | undefined;
  /**
   * true ONLY when event === 'event_time_known'.
   * read_present / asOf / fetchedAt / Date.now NEVER set this.
   */
  allowClaimEventTime: boolean;
  mismatches: string[];
  message: string;
  /** Display label for the event axis (locale time or EVENT_TIME_MISSING_LABEL). */
  eventLabel: string;
  dataAttr: typeof EVENT_TIME_VS_READ_REFRESH_ATTR;
  dataState: EventTimeVsReadRefreshOutcome;
};

/** Field names that are read/refresh/fetch watermarks — not event occurrence. */
const READ_REFRESH_FIELDS = new Set([
  'fetchedat',
  'refreshedat',
  'readat',
  'asof',
  'consumedat',
  'validatedat',
  'observedat', // council observation-of-source, not runtime event occurrence
  'now',
  'nowns',
  'nowms',
  'datenow',
]);

/** Field names that are event / occurrence times. */
const EVENT_OCCURRENCE_FIELDS = new Set([
  'occurredat',
  'createdat',
  'eventtime',
  'time', // ProcessStep.time from occurred_at / created_at
  'publishedat',
]);

function clean(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

function fieldKey(name: string): string {
  return name.trim().toLowerCase().replace(/[_-]/g, '');
}

/** True when the field name is a read/refresh/fetch watermark. */
export function isReadRefreshFetchField(fieldName: string | null | undefined): boolean {
  const key = clean(fieldName);
  if (!key) return false;
  return READ_REFRESH_FIELDS.has(fieldKey(key));
}

/** True when the field name is an event / occurrence timestamp. */
export function isEventOccurrenceField(fieldName: string | null | undefined): boolean {
  const key = clean(fieldName);
  if (!key) return false;
  return EVENT_OCCURRENCE_FIELDS.has(fieldKey(key));
}

/**
 * Parse an event-occurrence timestamp.
 * Missing / blank / invalid → undefined (honest missing).
 * NEVER returns Date.now(), 0, or a read/refresh stand-in.
 */
export function parseEventOccurrenceTime(
  value: string | number | null | undefined,
): number | undefined {
  if (value == null) return undefined;
  if (typeof value === 'number') {
    // Reject non-finite and epoch-0 stand-ins used as "missing filled with 0".
    if (!Number.isFinite(value) || value <= 0) return undefined;
    return value;
  }
  const trimmed = value.trim();
  if (!trimmed) return undefined;
  const parsed = Date.parse(trimmed);
  if (!Number.isFinite(parsed) || parsed <= 0) return undefined;
  return parsed;
}

/**
 * Format event occurrence for UI.
 * Missing / invalid → EVENT_TIME_MISSING_LABEL. Never invents from now.
 */
export function formatEventOccurrenceTime(
  value: string | number | null | undefined,
  options?: { locale?: string },
): string {
  const ms = parseEventOccurrenceTime(value);
  if (ms == null) return EVENT_TIME_MISSING_LABEL;
  return new Date(ms).toLocaleString(options?.locale ?? 'zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/**
 * Format a read/refresh watermark with an explicit prefix so it cannot be
 * mistaken for event occurrence time.
 */
export function formatReadWatermarkTime(
  value: string | number | null | undefined,
  options?: { locale?: string },
): string {
  const ms = parseEventOccurrenceTime(value);
  if (ms == null) return `${READ_WATERMARK_LABEL_PREFIX} ${EVENT_TIME_MISSING_LABEL}`;
  const body = new Date(ms).toLocaleString(options?.locale ?? 'zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
  return `${READ_WATERMARK_LABEL_PREFIX} ${body}`;
}

function eventStateFromMs(ms: number | undefined, provided: boolean): EventOccurrenceState {
  if (!provided) return 'event_time_missing';
  if (ms == null) return 'event_time_invalid';
  return 'event_time_known';
}

function result(
  event: EventOccurrenceState,
  read: ReadRefreshState,
  outcome: EventTimeVsReadRefreshOutcome,
  eventMs: number | undefined,
  mismatches: string[],
  message: string,
): EventTimeVsReadRefreshAxes {
  return {
    event,
    read,
    outcome,
    eventMs,
    allowClaimEventTime: event === 'event_time_known' && outcome === 'orthogonal_ok',
    mismatches,
    message,
    eventLabel:
      event === 'event_time_known' && eventMs != null
        ? formatEventOccurrenceTime(eventMs)
        : EVENT_TIME_MISSING_LABEL,
    dataAttr: EVENT_TIME_VS_READ_REFRESH_ATTR,
    dataState: outcome,
  };
}

/**
 * Resolve the event display time honestly.
 *
 * Prefer occurredAt, then event createdAt / step.time.
 * fetchedAt / refreshedAt / readAt / asOf / nowMs are NEVER used as event time.
 * When event time is missing → event_time_missing_honest (not a fabricated clock).
 */
export function resolveEventDisplayTime(input: {
  occurredAt?: string | number | null;
  /** Event / command / run creation time (occurrence axis). */
  createdAt?: string | number | null;
  /** ProcessStep.time or other occurrence wall-clock string. */
  eventTime?: string | number | null;
  /** Forbidden substitutes — consumed only to detect conflation. */
  fetchedAt?: string | number | null;
  refreshedAt?: string | number | null;
  readAt?: string | number | null;
  asOf?: string | number | null;
  /** Date.now() candidate — never becomes eventMs. */
  nowMs?: number | null;
  /**
   * Caller claim that a read/refresh/fetch/now value IS the event time
   * (e.g. UI wiring asOf into the event <time>).
   */
  claimEventTimeFromRead?: boolean;
  /** Which field the UI is about to render as event time (for field-name checks). */
  displayFieldName?: string | null;
}): EventTimeVsReadRefreshAxes {
  const occurred = parseEventOccurrenceTime(input.occurredAt ?? undefined);
  const created = parseEventOccurrenceTime(input.createdAt ?? undefined);
  const step = parseEventOccurrenceTime(input.eventTime ?? undefined);
  const eventMs = occurred ?? created ?? step;

  const eventProvided =
    input.occurredAt != null ||
    input.createdAt != null ||
    input.eventTime != null;
  // Treat blank strings as "provided but empty" → missing/invalid, not absent.
  const eventNonBlank =
    clean(typeof input.occurredAt === 'string' ? input.occurredAt : undefined) != null ||
    clean(typeof input.createdAt === 'string' ? input.createdAt : undefined) != null ||
    clean(typeof input.eventTime === 'string' ? input.eventTime : undefined) != null ||
    (typeof input.occurredAt === 'number' && Number.isFinite(input.occurredAt)) ||
    (typeof input.createdAt === 'number' && Number.isFinite(input.createdAt)) ||
    (typeof input.eventTime === 'number' && Number.isFinite(input.eventTime));

  const event = eventStateFromMs(
    eventMs,
    eventProvided && (eventNonBlank || eventMs != null),
  );
  // Refine: blank string provided → missing; non-blank invalid parse → invalid.
  let eventState: EventOccurrenceState = event;
  if (eventProvided && !eventNonBlank) eventState = 'event_time_missing';
  else if (eventNonBlank && eventMs == null) eventState = 'event_time_invalid';
  else if (eventMs != null) eventState = 'event_time_known';
  else if (!eventProvided) eventState = 'event_time_missing';

  const readPresent =
    parseEventOccurrenceTime(input.fetchedAt ?? undefined) != null ||
    parseEventOccurrenceTime(input.refreshedAt ?? undefined) != null ||
    parseEventOccurrenceTime(input.readAt ?? undefined) != null ||
    parseEventOccurrenceTime(input.asOf ?? undefined) != null ||
    (typeof input.nowMs === 'number' && Number.isFinite(input.nowMs) && input.nowMs > 0);

  const readProvided =
    input.fetchedAt != null ||
    input.refreshedAt != null ||
    input.readAt != null ||
    input.asOf != null ||
    input.nowMs != null;

  const read: ReadRefreshState = readPresent
    ? 'read_present'
    : readProvided
      ? 'read_unknown'
      : 'read_none';

  if (
    !eventProvided &&
    !readProvided &&
    input.claimEventTimeFromRead !== true &&
    !clean(input.displayFieldName ?? undefined)
  ) {
    return result(
      'event_time_missing',
      'read_none',
      'not_assessable',
      undefined,
      [],
      '事件时间轴与读取/刷新轴均未提供；无法核对，不自动代填。',
    );
  }

  const mismatches: string[] = [];

  // Forbidden: UI displays a read/refresh field name as event occurrence.
  if (input.displayFieldName && isReadRefreshFetchField(input.displayFieldName)) {
    mismatches.push('displayFieldName');
    return result(
      eventState,
      read === 'read_none' ? 'read_present' : read,
      'read_as_event_time',
      undefined, // never leak read ms as eventMs
      mismatches,
      '不得用读取/刷新/抓取字段（fetchedAt / refreshedAt / readAt / asOf / now）代填事件时间。',
    );
  }

  // Forbidden: explicit claim that read/refresh/now is the event time.
  if (input.claimEventTimeFromRead === true) {
    mismatches.push('claimEventTimeFromRead');
    return result(
      eventState,
      read === 'read_none' ? 'read_present' : read,
      'read_as_event_time',
      undefined,
      mismatches,
      '读取截至 / 刷新时间 / Date.now 不得冒充事件发生时间；缺失应标「时间未记录」。',
    );
  }

  if (eventState === 'event_time_known') {
    return result(eventState, read, 'orthogonal_ok', eventMs, mismatches, '');
  }

  // Missing/invalid event time with optional read present → honest missing (do NOT fill).
  return result(
    eventState,
    read,
    'event_time_missing_honest',
    undefined,
    mismatches,
    read === 'read_present'
      ? '事件时间缺失；已有读取/刷新时间但不得代填，显示「时间未记录」。'
      : '事件时间缺失或无效；显示「时间未记录」，不用 Date.now 代填。',
  );
}

/**
 * Gate a UI claim that "this clock is the event occurrence time".
 * Blocks when the value comes from read/refresh/fetch/now, or when missing.
 */
export function gateEventTimeClaim(input: {
  occurredAt?: string | number | null;
  createdAt?: string | number | null;
  eventTime?: string | number | null;
  fetchedAt?: string | number | null;
  refreshedAt?: string | number | null;
  readAt?: string | number | null;
  asOf?: string | number | null;
  nowMs?: number | null;
  claimEventTimeFromRead?: boolean;
  displayFieldName?: string | null;
}): {
  allow: boolean;
  axes: EventTimeVsReadRefreshAxes;
} {
  const axes = resolveEventDisplayTime(input);
  return {
    allow: axes.allowClaimEventTime,
    axes,
  };
}

/** UI data-attr helper — outcomes stay distinct. */
export function eventTimeVsReadRefreshDataProps(
  outcome: EventTimeVsReadRefreshOutcome,
): { [EVENT_TIME_VS_READ_REFRESH_ATTR]: EventTimeVsReadRefreshOutcome } {
  return { [EVENT_TIME_VS_READ_REFRESH_ATTR]: outcome };
}
