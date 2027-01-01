import { describe, expect, it } from 'vitest';
import { localDate, nextRev } from './time';

describe('localDate', () => {
  it('uses the entry time zone, not UTC', () => {
    expect(localDate('2027-03-15T04:30:00Z', 'America/Chicago')).toBe('2027-03-14');
    expect(localDate('2027-03-15T04:30:00Z', 'Asia/Tokyo')).toBe('2027-03-15');
    expect(localDate('2028-02-29T12:00:00Z', 'UTC')).toBe('2028-02-29');
  });
  it('revisions always increase', () => {
    const a = nextRev(), b = nextRev(), c = nextRev();
    expect(b).toBeGreaterThan(a);
    expect(c).toBeGreaterThan(b);
  });
});
