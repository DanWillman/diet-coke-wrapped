import { describe, expect, it } from 'vitest';
import { monthGrid, step, RAMP } from './chart';

describe('chart helpers', () => {
  it('buckets counts into ramp steps', () => {
    expect(step(0, 4)).toBe(-1);
    expect(step(1, 4)).toBe(0);
    expect(step(4, 4)).toBe(3);
    expect(step(12, 12)).toBe(RAMP.length - 1);
    expect(step(1, 12)).toBe(0);
  });
  it('lays out a month with Sunday first', () => {
    const jan = monthGrid(2027, 0); // Jan 1 2027 is a Friday
    expect(jan.slice(0, 5)).toEqual([null, null, null, null, null]);
    expect(jan[5]).toBe('2027-01-01');
    expect(monthGrid(2028, 1).filter(Boolean)).toHaveLength(29); // leap February
  });
});
