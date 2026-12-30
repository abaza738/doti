import { addDays as addD, format, parse, differenceInCalendarDays } from 'date-fns'
import { formatInTimeZone } from 'date-fns-tz'

// Date-only values stay "YYYY-MM-DD" strings end to end. They are parsed as
// local calendar dates and never pass through Date.toISOString().

export function parseDay(s: string): Date {
  return parse(s, 'yyyy-MM-dd', new Date(2000, 0, 1))
}

export function toDay(d: Date): string {
  return format(d, 'yyyy-MM-dd')
}

/** Today's date in the user's time zone. */
export function todayIn(timeZone: string, now = new Date()): string {
  try {
    return formatInTimeZone(now, timeZone, 'yyyy-MM-dd')
  } catch {
    return toDay(now)
  }
}

export function addDays(s: string, n: number): string {
  return toDay(addD(parseDay(s), n))
}

export function daysBetween(from: string, to: string): number {
  return differenceInCalendarDays(parseDay(to), parseDay(from))
}

/** "Fri, Dec 11" this year, "Fri, Dec 11, 2025" otherwise. */
export function formatDay(s: string, today: string): string {
  const d = parseDay(s)
  return format(d, s.slice(0, 4) === today.slice(0, 4) ? 'EEE, MMM d' : 'EEE, MMM d, yyyy')
}

/** A day near today by its weekday, "Thu"; a week or more away, "Dec 3". */
export function shortDay(s: string, today: string): string {
  return Math.abs(daysBetween(today, s)) < 7 ? format(parseDay(s), 'EEE') : formatDay(s, today).replace(/^\w+, /, '')
}

export function weekStartOf(s: string, weekStart: number): string {
  const d = parseDay(s)
  return addDays(s, -((d.getDay() - weekStart + 7) % 7))
}

export function monthKey(s: string): string {
  return s.slice(0, 7)
}

export function prevMonthKey(s: string): string {
  const [y, m] = s.split('-').map(Number) as [number, number]
  return m === 1 ? `${y - 1}-12` : `${y}-${String(m - 1).padStart(2, '0')}`
}

/** "2026-12" -> "Dec 2026" */
export function monthLabel(key: string): string {
  return format(parse(key, 'yyyy-MM', new Date(2000, 0, 1)), 'MMM yyyy')
}

/** Overdue: a due date before the user's local today. */
export function isOverdue(due: string | null | undefined, today: string): boolean {
  return !!due && due < today
}

export function dueLabel(due: string, today: string): string {
  if (due === today) return 'due today'
  if (due === addDays(today, 1)) return 'due tomorrow'
  return (due < today ? 'overdue, ' : 'due ') + formatDay(due, today)
}

/** "Week of Dec 7" */
export function weekLabel(weekStart: string, today: string): string {
  return 'Week of ' + formatDay(weekStart, today).replace(/^\w+, /, '')
}

export function formatDateTime(iso: string, timeZone: string): string {
  return formatInTimeZone(iso, timeZone, 'MMM d, yyyy, HH:mm')
}
