import { describe, expect, it } from 'vitest';
import {
  EVENT_TIME_MISSING_LABEL,
  EVENT_TIME_VS_READ_REFRESH_ATTR,
  READ_WATERMARK_LABEL_PREFIX,
  eventTimeVsReadRefreshDataProps,
  formatEventOccurrenceTime,
  formatReadWatermarkTime,
  gateEventTimeClaim,
  isEventOccurrenceField,
  isReadRefreshFetchField,
  parseEventOccurrenceTime,
  resolveEventDisplayTime,
} from './event-time-vs-read-refresh-honesty';

describe('field axis classifiers', () => {
  it('marks fetchedAt / refreshedAt / readAt / asOf / now as read-refresh', () => {
    expect(isReadRefreshFetchField('fetchedAt')).toBe(true);
    expect(isReadRefreshFetchField('refreshed_at')).toBe(true);
    expect(isReadRefreshFetchField('readAt')).toBe(true);
    expect(isReadRefreshFetchField('asOf')).toBe(true);
    expect(isReadRefreshFetchField('now')).toBe(true);
    expect(isReadRefreshFetchField('nowMs')).toBe(true);
  });

  it('marks occurredAt / createdAt / time as event occurrence', () => {
    expect(isEventOccurrenceField('occurredAt')).toBe(true);
    expect(isEventOccurrenceField('created_at')).toBe(true);
    expect(isEventOccurrenceField('time')).toBe(true);
    expect(isEventOccurrenceField('fetchedAt')).toBe(false);
  });
});

describe('parseEventOccurrenceTime', () => {
  it('parses ISO occurrence times', () => {
    const ms = parseEventOccurrenceTime('2026-10-31T12:00:00.000Z');
    expect(ms).toBe(Date.parse('2026-10-31T12:00:00.000Z'));
  });

  it('blank / null / invalid → undefined (honest missing, not 0 or Date.now)', () => {
    expect(parseEventOccurrenceTime('')).toBeUndefined();
    expect(parseEventOccurrenceTime('   ')).toBeUndefined();
    expect(parseEventOccurrenceTime(null)).toBeUndefined();
    expect(parseEventOccurrenceTime(undefined)).toBeUndefined();
    expect(parseEventOccurrenceTime('not-a-date')).toBeUndefined();
    expect(parseEventOccurrenceTime(0)).toBeUndefined();
    expect(parseEventOccurrenceTime(-1)).toBeUndefined();
    expect(parseEventOccurrenceTime(NaN)).toBeUndefined();
  });

  it('positive finite numbers pass through', () => {
    expect(parseEventOccurrenceTime(1_700_000_000_000)).toBe(1_700_000_000_000);
  });
});

describe('formatEventOccurrenceTime / formatReadWatermarkTime', () => {
  it('missing → 时间未记录', () => {
    expect(formatEventOccurrenceTime('')).toBe(EVENT_TIME_MISSING_LABEL);
    expect(formatEventOccurrenceTime(undefined)).toBe(EVENT_TIME_MISSING_LABEL);
    expect(formatEventOccurrenceTime(0)).toBe(EVENT_TIME_MISSING_LABEL);
  });

  it('read watermark keeps distinct prefix (never bare event label alone as asOf)', () => {
    const label = formatReadWatermarkTime('2026-10-31T12:00:00.000Z');
    expect(label.startsWith(READ_WATERMARK_LABEL_PREFIX)).toBe(true);
    expect(label).not.toBe(formatEventOccurrenceTime('2026-10-31T12:00:00.000Z'));
  });
});

describe('resolveEventDisplayTime', () => {
  it('both omitted → not_assessable', () => {
    const a = resolveEventDisplayTime({});
    expect(a.outcome).toBe('not_assessable');
    expect(a.allowClaimEventTime).toBe(false);
    expect(a.eventMs).toBeUndefined();
  });

  it('occurredAt known → orthogonal_ok; allowClaimEventTime', () => {
    const a = resolveEventDisplayTime({
      occurredAt: '2026-10-31T08:00:00.000Z',
      asOf: '2026-10-31T12:00:00.000Z',
      fetchedAt: '2026-10-31T12:05:00.000Z',
    });
    expect(a.event).toBe('event_time_known');
    expect(a.read).toBe('read_present');
    expect(a.outcome).toBe('orthogonal_ok');
    expect(a.allowClaimEventTime).toBe(true);
    expect(a.eventMs).toBe(Date.parse('2026-10-31T08:00:00.000Z'));
    // asOf / fetchedAt must NOT replace eventMs
    expect(a.eventMs).not.toBe(Date.parse('2026-10-31T12:00:00.000Z'));
    expect(a.eventMs).not.toBe(Date.parse('2026-10-31T12:05:00.000Z'));
  });

  it('missing occurredAt with asOf/fetchedAt/now → honest missing (no fill)', () => {
    const now = Date.parse('2026-10-31T15:00:00.000Z');
    const a = resolveEventDisplayTime({
      occurredAt: '',
      asOf: '2026-10-31T12:00:00.000Z',
      fetchedAt: '2026-10-31T12:05:00.000Z',
      nowMs: now,
    });
    expect(a.event).toBe('event_time_missing');
    expect(a.read).toBe('read_present');
    expect(a.outcome).toBe('event_time_missing_honest');
    expect(a.allowClaimEventTime).toBe(false);
    expect(a.eventMs).toBeUndefined();
    expect(a.eventLabel).toBe(EVENT_TIME_MISSING_LABEL);
    expect(a.message).toContain('不得代填');
  });

  it('claimEventTimeFromRead → read_as_event_time (blocked)', () => {
    const a = resolveEventDisplayTime({
      asOf: '2026-10-31T12:00:00.000Z',
      claimEventTimeFromRead: true,
    });
    expect(a.outcome).toBe('read_as_event_time');
    expect(a.allowClaimEventTime).toBe(false);
    expect(a.eventMs).toBeUndefined();
    expect(a.mismatches).toContain('claimEventTimeFromRead');
  });

  it('displayFieldName=fetchedAt → read_as_event_time', () => {
    const a = resolveEventDisplayTime({
      occurredAt: '2026-10-31T08:00:00.000Z',
      displayFieldName: 'fetchedAt',
    });
    expect(a.outcome).toBe('read_as_event_time');
    expect(a.allowClaimEventTime).toBe(false);
    expect(a.eventMs).toBeUndefined();
  });

  it('Date.now alone never becomes event time', () => {
    const a = resolveEventDisplayTime({ nowMs: Date.now() });
    expect(a.allowClaimEventTime).toBe(false);
    expect(a.eventMs).toBeUndefined();
    expect(a.outcome).toBe('event_time_missing_honest');
  });

  it('createdAt / eventTime fall back when occurredAt omitted', () => {
    const a = resolveEventDisplayTime({
      createdAt: '2026-10-30T10:00:00.000Z',
    });
    expect(a.event).toBe('event_time_known');
    expect(a.eventMs).toBe(Date.parse('2026-10-30T10:00:00.000Z'));
    expect(a.outcome).toBe('orthogonal_ok');
  });

  it('prefer occurredAt over createdAt / asOf', () => {
    const a = resolveEventDisplayTime({
      occurredAt: '2026-10-31T01:00:00.000Z',
      createdAt: '2026-10-31T02:00:00.000Z',
      asOf: '2026-10-31T03:00:00.000Z',
    });
    expect(a.eventMs).toBe(Date.parse('2026-10-31T01:00:00.000Z'));
  });

  it('invalid non-blank occurredAt → event_time_invalid + honest missing label', () => {
    const a = resolveEventDisplayTime({ occurredAt: 'bogus' });
    expect(a.event).toBe('event_time_invalid');
    expect(a.outcome).toBe('event_time_missing_honest');
    expect(a.eventLabel).toBe(EVENT_TIME_MISSING_LABEL);
  });
});

describe('gateEventTimeClaim', () => {
  it('blocks asOf-as-event claim', () => {
    const g = gateEventTimeClaim({
      asOf: '2026-10-31T12:00:00.000Z',
      claimEventTimeFromRead: true,
    });
    expect(g.allow).toBe(false);
    expect(g.axes.outcome).toBe('read_as_event_time');
  });

  it('allows real occurredAt', () => {
    const g = gateEventTimeClaim({
      occurredAt: '2026-10-31T08:00:00.000Z',
    });
    expect(g.allow).toBe(true);
    expect(g.axes.outcome).toBe('orthogonal_ok');
  });

  it('blocks missing event time even when nowMs present', () => {
    const g = gateEventTimeClaim({ nowMs: Date.now() });
    expect(g.allow).toBe(false);
  });
});

describe('data props', () => {
  it('exposes distinct data attr', () => {
    const props = eventTimeVsReadRefreshDataProps('read_as_event_time');
    expect(props[EVENT_TIME_VS_READ_REFRESH_ATTR]).toBe('read_as_event_time');
  });
});
