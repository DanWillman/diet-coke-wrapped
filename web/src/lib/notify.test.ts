import { describe, expect, it } from 'vitest';
import { daysText, deviceLabel, keyBytes, minuteToTime, timeToMinute, WEEKDAYS } from './notify';

describe('reminder helpers', () => {
  it('describes days', () => {
    expect(daysText(127)).toBe('Every day');
    expect(daysText(WEEKDAYS)).toBe('Weekdays');
    expect(daysText(0b1000001)).toBe('Weekends');
    expect(daysText(0b0101010)).toBe('Mon, Wed, Fri');
  });
  it('converts times', () => {
    expect(minuteToTime(905)).toBe('15:05');
    expect(timeToMinute('07:30')).toBe(450);
    expect(timeToMinute('24:00')).toBeNull();
  });
  it('decodes base64url keys', () => {
    expect(Array.from(keyBytes('AQID_-8'))).toEqual([1, 2, 3, 255, 239]);
  });
  it('labels devices', () => {
    expect(deviceLabel('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)')).toBe('iPhone');
    expect(deviceLabel('Mozilla/5.0 (Linux; Android 15)')).toBe('Android phone');
  });
});
