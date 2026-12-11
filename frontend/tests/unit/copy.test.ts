import { describe, expect, it } from 'vitest'
import type { Win } from '~/types'
import { nudgeText, oneOnOneText, winsAsMarkdown, winsAsText } from '~/utils/copy'
import { deviceLabel } from '~/utils/device'

const w = (text: string, goalId: string | null, impact: string | null, date: string) => ({ id: text, text, goalId, impact, date, tags: [] }) as unknown as Win
const goals = [{ id: 'g1', title: 'Lead sharding' }, { id: 'g2', title: 'Mentor' }]

describe('copy formats', () => {
  it('formats wins grouped by goal, unlinked last', () => {
    const wins = [w('Fixed N+1.', null, null, '2026-12-02'), w('Shipped shard map', 'g1', 'p95 down 40%', '2026-12-01')]
    expect(winsAsText(wins, goals)).toBe(
      'Lead sharding\n- Shipped shard map. Impact: p95 down 40% (2026-12-01)\n\nNot linked to a goal\n- Fixed N+1. (2026-12-02)')
    expect(winsAsMarkdown(wins, goals)).toBe(
      '## Lead sharding\n\n- Shipped shard map. Impact: p95 down 40% (2026-12-01)\n\n## Not linked to a goal\n\n- Fixed N+1. (2026-12-02)\n')
  })

  it('treats a win on a deleted goal as unlinked', () => {
    expect(winsAsText([w('A', 'gone', null, '2026-12-01')], goals)).toBe('Not linked to a goal\n- A. (2026-12-01)')
  })

  it('formats the 1:1 prep and nudge', () => {
    expect(oneOnOneText({
      name: 'Priya Nair', date: '2026-12-11',
      iOwe: [{ text: 'Send draft', dueDate: '2026-12-10' }], theyOwe: [],
      entries: [{ date: '2026-12-09', text: 'Paired on CI' }],
    })).toBe('1:1 with Priya Nair, 2026-12-11\nI owe:\n- Send draft (due 2026-12-10)\nWaiting on Priya Nair:\nRecent work together:\n- 2026-12-09: Paired on CI')
    expect(nudgeText('Sam Rivera', 'the benchmarks.')).toBe('Hi Sam Rivera, checking in on the benchmarks. Any update?')
  })

  it('names devices', () => {
    expect(deviceLabel('Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0')).toBe('Firefox on Windows')
    expect(deviceLabel('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1')).toBe('Safari on iOS')
    expect(deviceLabel('curl/8.0')).toBe('Browser')
  })
})
