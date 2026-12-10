import {
  formatEtbCurrency,
  formatEventCategory,
  formatEventStatus,
  formatFileSize,
  formatMinorUnitsToCurrency,
  formatStartingPrice,
  parseDecimalToMinorUnits,
  resolveEventImageSrc,
} from './event-format.util';

describe('event-format.util', () => {
  it('parses decimal strings into exact integer minor units without float drift', () => {
    expect(parseDecimalToMinorUnits('1500.00')).toBe(150000);
    expect(parseDecimalToMinorUnits('19.99')).toBe(1999);
    expect(parseDecimalToMinorUnits('0.10') + parseDecimalToMinorUnits('0.20')).toBe(30);
    expect(formatMinorUnitsToCurrency(1999 * 3, 'ETB')).toBe('ETB 59.97');
    expect(formatMinorUnitsToCurrency(30, 'ETB')).toBe('ETB 0.30');
  });

  it('formats canonical decimal strings and numbers in ETB without masking invalid input as zero', () => {
    expect(formatEtbCurrency('1500.00')).toBe('ETB 1,500.00');
    expect(formatEtbCurrency(25000.5)).toBe('ETB 25,000.50');
    expect(formatEtbCurrency('0.00')).toBe('ETB 0.00');
    expect(formatEtbCurrency(null)).toBe('ETB 0.00');
    expect(formatEtbCurrency('')).toBe('ETB 0.00');
    expect(formatEtbCurrency('abc')).toBe('ETB —');
    expect(formatEtbCurrency('12abc')).toBe('ETB —');
    expect(formatEtbCurrency(Number.NaN)).toBe('ETB —');
  });

  it('formats starting prices for public event cards and maps invalid/negative values to Pricing TBA', () => {
    expect(formatStartingPrice(null)).toBe('Pricing TBA');
    expect(formatStartingPrice('')).toBe('Pricing TBA');
    expect(formatStartingPrice('   ')).toBe('Pricing TBA');
    expect(formatStartingPrice('abc')).toBe('Pricing TBA');
    expect(formatStartingPrice('12abc')).toBe('Pricing TBA');
    expect(formatStartingPrice('-50.00')).toBe('Pricing TBA');
    expect(formatStartingPrice('0.00')).toBe('Free');
    expect(formatStartingPrice('0')).toBe('Free');
    expect(formatStartingPrice('750.00')).toBe('From ETB 750.00');
  });

  it('formats file sizes, categories, statuses, and image URLs', () => {
    expect(formatFileSize(512)).toBe('512 B');
    expect(formatFileSize(2048)).toBe('2.0 KB');
    expect(formatFileSize(2 * 1024 * 1024)).toBe('2.00 MB');

    expect(formatEventCategory('CONFERENCE')).toBe('Conference');
    expect(formatEventStatus('CHANGES_REQUESTED')).toBe('Changes Requested');

    expect(resolveEventImageSrc(null)).toBeNull();
    expect(
      resolveEventImageSrc('/api/v1/events/evt-1/images/img-1'),
    ).toContain('/events/evt-1/images/img-1');
  });
});
