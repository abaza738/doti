import { describe, expect, it } from 'vitest'
import { addDays, dueLabel, formatDay, isOverdue, monthLabel, prevMonthKey, shortDay, todayIn, weekLabel, weekStartOf } from '~/utils/dates'

describe('dates', () => {
  it('formats days, adding the year outside the current one', () => {
    expect(formatDay('2026-12-11', '2026-12-11')).toBe('Fri, Dec 11')
    expect(formatDay('2025-12-11', '2026-12-11')).toBe('Thu, Dec 11, 2025')
  })

  it('names near days by weekday only while that is unambiguous', () => {
    expect(shortDay('2026-12-10', '2026-12-11')).toBe('Thu')
    expect(shortDay('2026-12-17', '2026-12-11')).toBe('Thu')
    expect(shortDay('2026-12-04', '2026-12-11')).toBe('Dec 4')
    expect(shortDay('2026-12-18', '2026-12-11')).toBe('Dec 18')
    expect(shortDay('2027-01-04', '2026-12-11')).toBe('Jan 4, 2027')
  })

  it('uses the user time zone for today, not the browser', () => {
    const now = new Date('2026-12-11T23:30:00Z')
    expect(todayIn('Asia/Tokyo', now)).toBe('2026-12-12')
    expect(todayIn('America/New_York', now)).toBe('2026-12-11')
    expect(todayIn('Not/AZone', now)).toMatch(/^\d{4}-\d{2}-\d{2}$/)
  })

  it('adds days across DST and month ends without drifting', () => {
    expect(addDays('2026-03-07', 1)).toBe('2026-03-08')
    expect(addDays('2026-03-08', 1)).toBe('2026-03-09')
    expect(addDays('2026-11-01', -1)).toBe('2026-10-31')
    expect(addDays('2024-02-28', 1)).toBe('2024-02-29')
  })

  it('finds the week start for Monday and Sunday weeks', () => {
    expect(weekStartOf('2026-12-13', 1)).toBe('2026-12-07') // Sunday -> Monday before
    expect(weekStartOf('2026-12-13', 0)).toBe('2026-12-13')
    expect(weekStartOf('2026-12-07', 1)).toBe('2026-12-07')
    expect(weekLabel('2026-12-07', '2026-12-11')).toBe('Week of Dec 7')
  })

  it('labels due dates', () => {
    expect(dueLabel('2026-12-11', '2026-12-11')).toBe('due today')
    expect(dueLabel('2026-12-12', '2026-12-11')).toBe('due tomorrow')
    expect(dueLabel('2026-12-09', '2026-12-11')).toBe('overdue, Wed, Dec 9')
    expect(dueLabel('2026-12-16', '2026-12-11')).toBe('due Wed, Dec 16')
    expect(isOverdue('2026-12-10', '2026-12-11')).toBe(true)
    expect(isOverdue('2026-12-11', '2026-12-11')).toBe(false)
    expect(isOverdue(null, '2026-12-11')).toBe(false)
  })

  it('handles month keys', () => {
    expect(prevMonthKey('2026-01-15')).toBe('2025-12')
    expect(prevMonthKey('2026-12-01')).toBe('2026-11')
    expect(monthLabel('2026-12')).toBe('Dec 2026')
  })
})
