import { describe, expect, it } from 'vitest';
import { clock, hour12, money, wrap } from './wrapped';

describe('wrapped text helpers', () => {
  it('wraps on word boundaries', () => {
    expect(wrap('Fountain Connoisseur', 11)).toEqual(['Fountain', 'Connoisseur']);
    expect(wrap('The Can Purist', 11)).toEqual(['The Can', 'Purist']);
    expect(wrap('  ', 10)).toEqual([]);
  });
  it('formats hours, clock times and money', () => {
    expect(hour12(0)).toBe('12 AM');
    expect(hour12(12)).toBe('12 PM');
    expect(hour12(15)).toBe('3 PM');
    expect(clock(8 * 60 + 5)).toBe('8:05 AM');
    expect(clock(23 * 60 + 59)).toBe('11:59 PM');
    expect(money(52678)).toBe('$526.78');
  });
});
