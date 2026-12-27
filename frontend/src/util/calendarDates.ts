// Calendar values carry no timezone. UTC is only a stable formatting reference,
// not an assertion that a calendar bucket is an instant at UTC midnight.
export function parseCalendarDate(value: string): Date | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return null;
  const date = new Date(`${value}T00:00:00Z`);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value ? date : null;
}

/** The moment a calendar date starts in this browser's time zone. */
export function localDayStart(value: string): Date | null {
  if (!parseCalendarDate(value)) return null;
  const [year, month, day] = value.split('-').map(Number);
  return new Date(year, month - 1, day);
}

/** The calendar date after today in this browser's time zone, as a date field's value. */
export function tomorrow(now = new Date()): string {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  return `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`;
}

export function parseOffsetTimestamp(value: string): Date | null {
  if (!/^\d{4}-\d{2}-\d{2}T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/i.test(value) || !parseCalendarDate(value.slice(0, 10))) return null;
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? date : null;
}

export function formatCalendarDate(value: string, style: 'short' | 'full' | 'numeric' = 'numeric', locale?: string): string {
  const date = parseCalendarDate(value);
  if (!date) return '—';
  return new Intl.DateTimeFormat(locale, {
    timeZone: 'UTC', month: style === 'numeric' ? 'numeric' : 'short', day: 'numeric',
    ...(style === 'full' ? { weekday: 'short', year: 'numeric' } : style === 'numeric' ? { year: 'numeric' } : {}),
  }).format(date);
}

export function utcDateFromTimestamp(value: string): string {
  const date = parseOffsetTimestamp(value);
  if (!date) throw Error('Invalid expiration timestamp');
  return date.toISOString().slice(0, 10);
}

export function invitationExpiryFields(value: string | null | undefined) {
  return value ? { expires_at: utcDateFromTimestamp(value), original_expires_at: value } : { expires_at: null, original_expires_at: null };
}

export function invitationExpiryTimestamp(value: string, original?: string | null): string {
  if (parseCalendarDate(value)) {
    // Preserve even sub-millisecond precision when an unrelated field is edited.
    if (original && utcDateFromTimestamp(original) === value) return original;
    return `${value}T23:59:59Z`;
  }
  if (!parseOffsetTimestamp(value)) throw Error('Choose a valid UTC expiry date or an offset timestamp');
  return value;
}
