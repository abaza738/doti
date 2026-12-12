import type { Commitment, Goal, LogEntry, Person, Resource, Task, WeeklyReview, Win } from '~/types'
import type { Params } from '~/stores/data'

/** Overdue first, then by due date, then undated, then oldest created. */
export function sortCommitments(items: Commitment[], today: string): Commitment[] {
  const overdue = (c: Commitment) => c.status === 'open' && !!c.dueDate && c.dueDate < today
  return [...items].sort((a, b) => {
    const oa = overdue(a), ob = overdue(b)
    if (oa !== ob) return oa ? -1 : 1
    if (a.dueDate !== b.dueDate) {
      if (!a.dueDate) return 1
      if (!b.dueDate) return -1
      return a.dueDate < b.dueDate ? -1 : 1
    }
    return a.createdAt < b.createdAt ? -1 : a.createdAt > b.createdAt ? 1 : 0
  })
}

const newestFirst = <T extends { date: string; createdAt: string }>(a: T, b: T) =>
  a.date !== b.date ? (a.date < b.date ? 1 : -1) : a.createdAt < b.createdAt ? 1 : a.createdAt > b.createdAt ? -1 : 0

export function sortList<T>(resource: Resource, items: T[], today: string): T[] {
  const list = items as unknown[]
  switch (resource) {
    case 'commitments':
      return sortCommitments(list as Commitment[], today) as T[]
    case 'log-entries':
      return [...(list as LogEntry[])].sort(newestFirst) as T[]
    case 'wins':
      return [...(list as Win[])].sort(newestFirst) as T[]
    case 'people':
      return [...(list as Person[])].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })) as T[]
    case 'goals':
      return [...(list as Goal[])].sort((a, b) =>
        (a.status === 'active') !== (b.status === 'active') ? (a.status === 'active' ? -1 : 1) : a.sortOrder - b.sortOrder) as T[]
    case 'weekly-reviews':
      return [...(list as WeeklyReview[])].sort((a, b) => (a.weekStart < b.weekStart ? 1 : -1)) as T[]
    case 'tasks':
      return [...(list as Task[])].sort((a, b) =>
        a.plannedFor !== b.plannedFor ? (a.plannedFor < b.plannedFor ? 1 : -1) : a.sortOrder - b.sortOrder) as T[]
    default:
      return items
  }
}

const inRange = (d: string, p: Params) => (!p.from || d >= p.from) && (!p.to || d <= p.to)

/** Does a new or changed item belong in a list fetched with these filters? */
export function listMatches(resource: Resource, item: unknown, p: Params, today: string): boolean {
  switch (resource) {
    case 'log-entries': {
      const e = item as LogEntry
      return inRange(e.date, p) && (!p.tag || e.tags.includes(p.tag)) && (!p.person || e.personIds.includes(p.person))
    }
    case 'wins': {
      const w = item as Win
      const goalOk = !p.goal || (p.goal === 'none' ? !w.goalId : w.goalId === p.goal)
      return inRange(w.date, p) && (!p.tag || w.tags.includes(p.tag)) && goalOk
    }
    case 'commitments': {
      const c = item as Commitment
      const s = p.status
      const statusOk = !s || s === 'all' || (s === 'closed' ? c.status !== 'open' : c.status === s)
      const createdOk = !p.createdTo || today <= p.createdTo
      return statusOk && createdOk && (!p.direction || c.direction === p.direction) && (!p.person || c.personId === p.person)
    }
    case 'people':
      return !p.archived || String((item as Person).archived) === p.archived
    case 'goals':
      return !p.status || (item as Goal).status === p.status
    case 'tasks':
      return !p.status || (item as Task).status === p.status
    default:
      return true
  }
}
