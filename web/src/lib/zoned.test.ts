import { describe, expect, it } from 'vitest';
import { instantToZoned, mlToOz, parseMoney, zonedToInstant } from './zoned';

describe('zoned time', () => {
  it('converts wall time in a zone to an instant and back', () => {
    expect(zonedToInstant('2027-01-15', '23:30', 'America/Chicago').toISOString()).toBe('2027-01-16T05:30:00.000Z');
    expect(zonedToInstant('2027-07-15', '23:30', 'America/Chicago').toISOString()).toBe('2027-07-16T04:30:00.000Z');
    expect(zonedToInstant('2027-07-15', '09:00', 'Asia/Tokyo').toISOString()).toBe('2027-07-15T00:00:00.000Z');
    expect(instantToZoned('2027-01-16T05:30:00Z', 'America/Chicago')).toEqual({ date: '2027-01-15', time: '23:30' });
  });
  it('handles DST changes', () => {
    // Fall back: 01:30 happens twice; either is acceptable, but it must round-trip to 01:30.
    const fb = zonedToInstant('2027-11-07', '01:30', 'America/Chicago');
    expect(instantToZoned(fb, 'America/Chicago')).toEqual({ date: '2027-11-07', time: '01:30' });
    // Just after spring forward.
    expect(zonedToInstant('2027-03-14', '03:30', 'America/Chicago').toISOString()).toBe('2027-03-14T08:30:00.000Z');
    expect(instantToZoned('2028-02-29T18:00:00Z', 'America/Chicago')).toEqual({ date: '2028-02-29', time: '12:00' });
  });
  it('formats units and money', () => {
    expect(mlToOz(355)).toBe('12');
    expect(mlToOz(500)).toBe('16.9');
    expect(parseMoney('$3.50')).toBe(350);
    expect(parseMoney('')).toBeNull();
    expect(parseMoney('abc')).toBeUndefined();
  });
});
