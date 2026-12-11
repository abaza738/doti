import { describe, expect, it } from 'vitest'
import type { Commitment } from '~/types'
import { listMatches, sortCommitments } from '~/utils/lists'

const c = (id: string, dueDate: string | null, createdAt = '2026-01-01T00:00:00Z', status: Commitment['status'] = 'open') =>
  ({ id, dueDate, createdAt, status, direction: 'i_owe', personId: 'p', personName: 'P', text: id, source: null }) as unknown as Commitment

describe('sortCommitments', () => {
  it('puts overdue first, then by due date, then undated, then oldest', () => {
    const today = '2026-12-11'
    const items = [
      c('undated-new', null, '2026-02-01T00:00:00Z'),
      c('later', '2026-12-20'),
      c('undated-old', null, '2026-01-01T00:00:00Z'),
      c('overdue', '2026-12-01'),
      c('today', '2026-12-11'),
    ]
    expect(sortCommitments(items, today).map(x => x.id)).toEqual(['overdue', 'today', 'later', 'undated-old', 'undated-new'])
  })

  it('does not count a done item as overdue', () => {
    const items = [c('later', '2026-12-20'), c('done-past', '2026-12-01', undefined, 'done')]
    expect(sortCommitments(items, '2026-12-11')[0]!.id).toBe('done-past') // still sorted by date, just not lifted
  })
})

describe('listMatches', () => {
  it('maps the Done filter to done and dropped', () => {
    expect(listMatches('commitments', c('a', null, undefined, 'dropped'), { status: 'closed' }, '2026-12-11')).toBe(true)
    expect(listMatches('commitments', c('a', null), { status: 'closed' }, '2026-12-11')).toBe(false)
  })

  it('filters wins by "none" goal', () => {
    const w = { date: '2026-12-01', tags: [], goalId: null }
    expect(listMatches('wins', w, { goal: 'none' }, '2026-12-11')).toBe(true)
    expect(listMatches('wins', { ...w, goalId: 'g' }, { goal: 'none' }, '2026-12-11')).toBe(false)
    expect(listMatches('wins', w, { from: '2026-12-02' }, '2026-12-11')).toBe(false)
  })
})
