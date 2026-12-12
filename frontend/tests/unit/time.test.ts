import { describe, expect, it, test } from 'vitest'
import { betterOffset, countUp, atOnOrAfter, clockTime, elapsedSince, formatDuration, formatRunning, formatTimer, offsetFrom } from '~/utils/time'

describe('time', () => {
  it('formats durations', () => {
    expect(formatDuration(0)).toBe('0m')
    expect(formatDuration(59)).toBe('0m')
    expect(formatDuration(3599)).toBe('59m')
    expect(formatDuration(3600)).toBe('1h')
    expect(formatDuration(3900)).toBe('1h 05m')
  })

  it('formats a running timer', () => {
    expect(formatTimer(0)).toBe('0:00')
    expect(formatTimer(65)).toBe('1:05')
    expect(formatTimer(3725)).toBe('1:02:05')
    expect(formatRunning(5)).toBe('0m 05s')
    expect(formatRunning(2564)).toBe('42m 44s')
    expect(formatRunning(3725)).toBe('1h 02m 05s')
  })

  it('counts from timestamps, not ticks, and corrects the device clock', () => {
    const start = '2026-12-11T09:00:00Z'
    const deviceNow = Date.parse('2026-12-11T10:00:00Z')
    expect(elapsedSince(start, deviceNow, 0)).toBe(3600) // after an hour asleep
    const offset = offsetFrom('2026-12-11T10:05:00Z', deviceNow) // device 5 min slow
    expect(offset).toBe(300_000)
    expect(elapsedSince(start, deviceNow, offset)).toBe(3900)
    expect(elapsedSince(start, Date.parse('2026-12-11T08:00:00Z'), 0)).toBe(0)
  })

  it('reads a typed stop time as the first such moment after the start', () => {
    // vitest runs with TZ=America/Los_Angeles; times are local to the device
    const since = new Date(2026, 11, 10, 17, 42).toISOString() // Thu 17:42
    expect(atOnOrAfter(since, '18:00')).toBe(new Date(2026, 11, 10, 18, 0).toISOString())
    expect(atOnOrAfter(since, '09:15')).toBe(new Date(2026, 11, 11, 9, 15).toISOString()) // past midnight
    expect(atOnOrAfter(since, '17:42')).toBe(since)
    expect(atOnOrAfter(since, 'nope')).toBeNull()
    expect(clockTime(since)).toBe('17:42')
  })
})

test('a total counts on from its answer and never steps back on the next one', () => {
  const start = '2026-12-12T09:00:00.700Z'
  const t0 = Date.parse(start)
  let shown = 0
  // an answer every 1.3 s, read every 100 ms; the server cuts to whole seconds
  for (let at = 0; at < 20_000; at += 1300) {
    const serverNow = new Date(t0 + at).toISOString()
    for (let ms = 0; ms < 1300; ms += 100) {
      const n = countUp(Math.floor(at / 1000), start, serverNow, t0 + at + ms, 0)
      expect(n).toBe(Math.floor((at + ms) / 1000))
      expect(n).toBeGreaterThanOrEqual(shown)
      shown = n
    }
  }
})

test('the clock offset keeps the least delayed measurement, and follows a moved device clock', () => {
  expect(betterOffset(null, -5000)).toBe(-5000)
  expect(betterOffset(-20, -200)).toBe(-20)
  expect(betterOffset(-200, -20)).toBe(-20)
  expect(betterOffset(0, -3_600_000)).toBe(-3_600_000)
})
