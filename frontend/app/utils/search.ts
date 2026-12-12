import type { SearchResults } from '~/types'

export interface SearchHit { key: string; to: string; text: string; meta: string }
export interface SearchGroup { label: string; hits: SearchHit[] }

/** Results grouped by type, each with the page that shows it. ?highlight=
 * makes that page scroll to the item and flash it. */
export function searchGroups(r: SearchResults, formatDay: (d: string) => string): SearchGroup[] {
  const groups: SearchGroup[] = [
    {
      label: 'Tasks',
      hits: r.entries.filter(e => e.status !== 'done').map(e => ({
        key: 'l' + e.id, to: `/now?highlight=${e.id}`, text: e.text, meta: e.status === 'active' ? 'Running' : e.status === 'parked' ? 'Parked' : formatDay(e.date),
      })),
    },
    { label: 'Log entries', hits: r.entries.filter(e => e.status === 'done').map(e => ({ key: 'l' + e.id, to: `/log?highlight=${e.id}`, text: e.text, meta: formatDay(e.date) })) },
    {
      label: 'Commitments',
      hits: r.commitments.map(c => ({
        key: 'c' + c.id, to: `/people?status=all&highlight=${c.id}`, text: c.text,
        meta: `${c.direction === 'i_owe' ? 'I owe' : 'Waiting on'} ${c.personName}${c.status === 'open' ? '' : ', ' + c.status}`,
      })),
    },
    { label: 'People', hits: r.people.map(p => ({ key: 'p' + p.id, to: `/people/${p.id}`, text: p.name, meta: p.role ?? '' })) },
    { label: 'Goals', hits: r.goals.map(g => ({ key: 'g' + g.id, to: `/goals?highlight=${g.id}`, text: g.title, meta: g.status === 'active' ? '' : g.status })) },
    { label: 'Check-ins', hits: r.checkins.map(c => ({ key: 'k' + c.id, to: `/goals?highlight=${c.id}`, text: c.text, meta: `${c.goalTitle}, ${c.month}` })) },
    { label: 'Wins', hits: r.wins.map(w => ({ key: 'w' + w.id, to: `/wins?highlight=${w.id}`, text: w.text, meta: formatDay(w.date) })) },
  ]
  return groups.filter(g => g.hits.length > 0)
}
