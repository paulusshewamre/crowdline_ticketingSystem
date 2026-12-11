import { environment } from '../../../environments/environment';
import {
  EVENT_CATEGORIES,
  EVENT_STATUSES,
  EventCategory,
  EventStatus,
} from '../../core/models/event.model';

/**
 * Strictly parses a canonical decimal string (e.g. "1500.00" or "19.99") or finite number
 * into exact integer minor units (santim/cents) without IEEE-754 float drift.
 * Returns null for empty, NaN, or non-numeric strings (such as "abc" or "12abc").
 */
export function tryParseDecimalToMinorUnits(
  amount: string | number | null | undefined,
): number | null {
  if (amount === null || amount === undefined) {
    return null;
  }

  if (typeof amount === 'number') {
    if (!Number.isFinite(amount)) {
      return null;
    }
    amount = amount.toString();
  }

  const raw = String(amount).trim();
  if (raw === '') {
    return null;
  }

  const match = /^([+-])?(?:(\d+)(?:\.(\d+))?|\.(\d+))$/.exec(raw);
  if (!match) {
    return null;
  }

  const sign = match[1] === '-' ? -1 : 1;
  const wholeStr = match[2] ?? '0';
  const fracRaw = match[3] ?? match[4] ?? '';
  const whole = Number.parseInt(wholeStr, 10);
  const paddedFrac = (fracRaw + '00').slice(0, 2);
  let minor = whole * 100 + Number.parseInt(paddedFrac, 10);

  if (fracRaw.length > 2 && Number.parseInt(fracRaw[2], 10) >= 5) {
    minor += 1;
  }

  return sign * minor;
}

/**
 * Parses a canonical decimal string or number into exact integer minor units,
 * returning 0 for null, empty, or invalid inputs.
 */
export function parseDecimalToMinorUnits(
  amount: string | number | null | undefined,
): number {
  return tryParseDecimalToMinorUnits(amount) ?? 0;
}

/**
 * Formats integer minor units (santim/cents) into canonical currency output
 * (e.g., 150000 -> "ETB 1,500.00", 5997 -> "ETB 59.97") without float math.
 */
export function formatMinorUnitsToCurrency(
  minorUnits: number,
  currency = 'ETB',
): string {
  const code = (currency || 'ETB').trim().toUpperCase();
  if (!Number.isFinite(minorUnits)) {
    return `${code} —`;
  }

  const rounded = Math.round(minorUnits);
  const sign = rounded < 0 ? '-' : '';
  const abs = Math.abs(rounded);
  const whole = Math.floor(abs / 100);
  const cents = String(abs % 100).padStart(2, '0');
  const formattedWhole = new Intl.NumberFormat('en-US', {
    maximumFractionDigits: 0,
  }).format(whole);

  return `${code} ${sign}${formattedWhole}.${cents}`;
}

/**
 * Formats a canonical decimal string or number into localized ETB display format
 * (e.g., "1500.00" -> "ETB 1,500.00", "0.00" -> "ETB 0.00") per DESIGN.md Section H.
 * Non-empty invalid inputs return "ETB —" rather than a misleading zero.
 */
export function formatEtbCurrency(
  amount: string | number | null | undefined,
  currency = 'ETB',
): string {
  const code = (currency || 'ETB').trim().toUpperCase();
  if (
    amount === null ||
    amount === undefined ||
    (typeof amount === 'string' && amount.trim() === '')
  ) {
    return `${code} 0.00`;
  }

  const minor = tryParseDecimalToMinorUnits(amount);
  if (minor === null) {
    return `${code} —`;
  }

  return formatMinorUnitsToCurrency(minor, code);
}

/**
 * Formats a public event's starting ticket price for discovery cards.
 * Null, empty, negative, or unparseable values display "Pricing TBA".
 */
export function formatStartingPrice(
  startingPrice: string | null | undefined,
  currency = 'ETB',
): string {
  const minor = tryParseDecimalToMinorUnits(startingPrice);
  if (minor === null || minor < 0) {
    return 'Pricing TBA';
  }
  if (minor === 0) {
    return 'Free';
  }
  return `From ${formatMinorUnitsToCurrency(minor, currency)}`;
}

/**
 * Formats a byte length into human-readable B, KB, or MB strings.
 */
export function formatFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0 B';
  }
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

/**
 * Converts an EventCategory enum code into its title-case display label.
 */
export function formatEventCategory(category: EventCategory | string): string {
  const found = EVENT_CATEGORIES.find((item) => item.value === category);
  if (found) {
    return found.label;
  }
  return category
    .toLowerCase()
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (ch) => ch.toUpperCase());
}

/**
 * Converts an EventStatus enum code into its title-case display label.
 */
export function formatEventStatus(status: EventStatus | string): string {
  const found = EVENT_STATUSES.find((item) => item.value === status);
  if (found) {
    return found.label;
  }
  return status
    .toLowerCase()
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (ch) => ch.toUpperCase());
}

/**
 * Resolves a backend image URL (such as "/api/v1/events/:id/images/:imgId")
 * cleanly against environment.apiBaseUrl.
 */
export function resolveEventImageSrc(
  relativeOrFullUrl: string | null | undefined,
): string | null {
  if (!relativeOrFullUrl) {
    return null;
  }
  if (/^https?:\/\//i.test(relativeOrFullUrl)) {
    return relativeOrFullUrl;
  }

  const base = environment.apiBaseUrl.replace(/\/+$/, '');
  if (base.endsWith('/api/v1') && relativeOrFullUrl.startsWith('/api/v1/')) {
    return `${base}${relativeOrFullUrl.slice('/api/v1'.length)}`;
  }
  if (relativeOrFullUrl.startsWith('/')) {
    return `${base}${relativeOrFullUrl}`;
  }
  return `${base}/${relativeOrFullUrl}`;
}

/**
 * Formats an ISO-8601 UTC timestamp as compact local browser time `yyyy-MM-dd HH:mm`
 * per DESIGN.md Section H for financial and audit tables.
 */
export function formatTableDateTime(isoDate: string | null | undefined): string {
  if (!isoDate) {
    return '—';
  }
  const date = new Date(isoDate);
  if (Number.isNaN(date.getTime())) {
    return '—';
  }
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

/**
 * Formats a decimal percentage string or number (e.g. "5", "7.50") into `XX.XX%`.
 */
export function formatPercentValue(
  rate: string | number | null | undefined,
): string {
  const minor = tryParseDecimalToMinorUnits(rate);
  if (minor === null) {
    return '—';
  }
  const sign = minor < 0 ? '-' : '';
  const abs = Math.abs(minor);
  const whole = Math.floor(abs / 100);
  const cents = String(abs % 100).padStart(2, '0');
  return `${sign}${whole}.${cents}%`;
}

/**
 * Extracts a safe attachment filename from a Content-Disposition header or returns fallback.
 */
export function parseContentDispositionFilename(
  headerValue: string | null | undefined,
  fallback: string,
): string {
  if (!headerValue) {
    return fallback;
  }
  const match = /filename\*?=(?:UTF-8''|")?([^";\r\n"]+)/i.exec(headerValue);
  if (!match || !match[1]) {
    return fallback;
  }
  const raw = match[1].trim().replace(/[/\\?%*:|"<>]/g, '-');
  return raw || fallback;
}
