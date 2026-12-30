// Durations and running timers. A timer is always "now minus start", never a
// count of ticks, so it is right after the tab slept or the laptop closed.

import { formatInTimeZone, fromZonedTime } from 'date-fns-tz'
import { addDays } from '~/utils/dates'

const pad = (n: number) => String(n).padStart(2, '0')

/** "0m", "59m", "1h", "1h 05m". */
export function formatDuration(seconds: number): string {
  const m = Math.floor(seconds / 60)
  const h = Math.floor(m / 60)
  if (h === 0) return `${m}m`
  return m % 60 === 0 ? `${h}h` : `${h}h ${pad(m % 60)}m`
}

/** Time spent, never read as nothing: "<1m", then as formatDuration. */
export const formatSpent = (seconds: number) => (seconds < 60 ? '<1m' : formatDuration(seconds))

/** "1:05", "1:02:05". */
export function formatTimer(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return h > 0 ? `${h}:${pad(m)}:${pad(s % 60)}` : `${m}:${pad(s % 60)}`
}

/** "42m 44s", "1h 02m 05s": time spent with its units, so it is not read as a time of day. */
export function formatRunning(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return `${h > 0 ? `${h}h ${pad(m)}` : m}m ${pad(s % 60)}s`
}

/** Server clock minus device clock, in ms. */
export function offsetFrom(serverNowIso: string, receivedAtMs: number): number {
  return Date.parse(serverNowIso) - receivedAtMs
}

/** The offset to use after measuring one. Network delay makes a measurement too
 * small, so the largest is the truest; a drop of over a second means the
 * device clock itself moved. Keeps a timer from stepping back on a refetch. */
export function betterOffset(current: number | null, measured: number): number {
  return current === null || measured > current || current - measured > 1000 ? measured : current
}

/** A total that was `seconds` (cut to whole seconds) at serverNow and has been
 * running since sinceIso, brought up to now. */
export function countUp(seconds: number, sinceIso: string, serverNowIso: string, nowMs: number, offsetMs: number): number {
  const at = Date.parse(serverNowIso)
  const cut = Math.max(0, at - Date.parse(sinceIso)) % 1000 // what the server left off
  return seconds + Math.max(0, Math.floor((cut + nowMs + offsetMs - at) / 1000))
}

/** Whole seconds since start, on the server's clock. Never negative. */
export function elapsedSince(startIso: string, nowMs: number, offsetMs: number): number {
  return Math.max(0, Math.floor((nowMs + offsetMs - Date.parse(startIso)) / 1000))
}

/** "17:42", 24-hour, in the user's zone. */
export function clockTime(iso: string | number, timeZone: string): string {
  return formatInTimeZone(iso, timeZone, 'HH:mm')
}

/** A day and "HH:MM" in the user's zone as a moment. */
export function momentAt(day: string, hhmm: string, timeZone: string): string {
  return fromZonedTime(`${day}T${hhmm}`, timeZone).toISOString()
}

/** A typed "HH:MM" as the first such moment at or after `sinceIso`, so a stop
 * time past midnight lands on the next day. Null when it can't be read. */
export function atOnOrAfter(sinceIso: string, hhmm: string, timeZone: string): string | null {
  const m = /^(\d{1,2}):(\d{2})$/.exec(hhmm)
  if (!m) return null
  const since = Date.parse(sinceIso)
  const day = formatInTimeZone(since, timeZone, 'yyyy-MM-dd')
  const on = (d: string) => momentAt(d, `${pad(Number(m[1]))}:${m[2]}`, timeZone)
  let at = on(day)
  if (Date.parse(at) < since - 60_000) at = on(addDays(day, 1))
  return Date.parse(at) < since ? new Date(since).toISOString() : at
}
