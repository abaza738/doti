import { describe, expect, it } from 'vitest'
import { check, commitmentSchema, logEntrySchema, tagsSchema, winSchema, deleteAccountSchema } from '~/utils/schemas'

describe('schemas', () => {
  it('trims and requires text', () => {
    const r = check(logEntrySchema, { date: '2026-12-11', text: '   ' })
    expect(r).toEqual({ ok: false, errors: { text: 'Required' } })
    const ok = check(logEntrySchema, { date: '2026-12-11', text: ' Shipped ' })
    expect(ok.ok && ok.data.text).toBe('Shipped')
  })

  it('caps lengths like the API', () => {
    const r = check(logEntrySchema, { date: '2026-12-11', text: 'x'.repeat(1001) })
    expect(!r.ok && r.errors.text).toBe('Must be 1000 characters or fewer')
  })

  it('dedupes tags case-insensitively and caps them', () => {
    expect(tagsSchema.parse(['CI', 'ci', ' perf ', ''])).toEqual(['ci', 'perf'])
    expect(tagsSchema.safeParse(Array.from({ length: 11 }, (_, i) => `t${i}`)).success).toBe(false)
    expect(tagsSchema.safeParse(['x'.repeat(31)]).success).toBe(false)
  })

  it('needs a person on a commitment and maps empty optionals to null', () => {
    expect(check(commitmentSchema, { personId: '', text: 'x', direction: 'i_owe' })).toEqual({ ok: false, errors: { personId: 'Required' } })
    const r = check(commitmentSchema, { personId: 'p', text: 'x', direction: 'they_owe', dueDate: '', source: '' })
    expect(r.ok && [r.data.dueDate, r.data.source]).toEqual([null, null])
  })

  it('accepts a win with no goal', () => {
    const r = check(winSchema, { text: 'Win', impact: '', goalId: '', date: '2026-12-11', tags: [] })
    expect(r.ok && [r.data.goalId, r.data.impact]).toEqual([null, null])
  })

  it('needs the delete phrase', () => {
    expect(deleteAccountSchema.safeParse({ confirm: 'delete' }).success).toBe(false)
    expect(deleteAccountSchema.safeParse({ confirm: 'Delete my data' }).success).toBe(true)
  })
})
