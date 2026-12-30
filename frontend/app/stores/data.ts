import { defineStore } from 'pinia'
import type { Page, Resource } from '~/types'
import { ApiFailure } from '~/composables/useApi'
import { listMatches, sortList } from '~/utils/lists'

export type Params = Record<string, string | undefined>
type Status = 'loading' | 'ready' | 'error'

export interface ListState<T = unknown> {
  key: string
  resource: Resource
  params: Params
  all: boolean
  items: T[]
  nextCursor: string | null
  status: Status
  error: string
  slow: boolean
  loadingMore: boolean
}

export interface QueryState<T = unknown> {
  key: string
  path: string
  query: Params
  deps: Resource[]
  data: T | null
  status: Status
  error: string
  slow: boolean
  at: number // device time when data arrived
}

/** Which change events make a list stale. An entry list shows win state and
 * people chips, so it also listens for wins and people. */
const DEPENDS: Record<Resource, Resource[]> = {
  entries: ['entries', 'wins', 'people', 'goals', 'commitments'],
  people: ['people', 'commitments'],
  commitments: ['commitments', 'people'],
  goals: ['goals', 'wins'],
  wins: ['wins', 'goals', 'entries'],
  'weekly-reviews': ['weekly-reviews'],
  me: ['me'],
  clock: ['clock'],
}

const PATHS: Partial<Record<Resource, string>> = {
  entries: '/api/entries',
  people: '/api/people',
  commitments: '/api/commitments',
  goals: '/api/goals',
  wins: '/api/wins',
  'weekly-reviews': '/api/weekly-reviews',
}

const SLOW_MS = 10_000

function keyOf(path: string, params: Params) {
  const q = Object.entries(params).filter(([, v]) => v !== undefined && v !== '').sort()
  return path + '?' + new URLSearchParams(q as [string, string][]).toString()
}

function message(e: unknown) {
  return e instanceof ApiFailure ? e.message : 'Something went wrong. Try again.'
}

function hasId(x: unknown): x is { id: string } {
  return typeof x === 'object' && x !== null && 'id' in x
}

/** One cache for every list and one-off query on screen. Writes update it
 * optimistically; change events from the server refetch what they touch. */
export const useData = defineStore('data', () => {
  const lists = reactive<Record<string, ListState>>({})
  const queries = reactive<Record<string, QueryState>>({})
  const api = useApi()

  function withSlowFlag<T extends { slow: boolean; status: Status }>(s: T, run: Promise<unknown>) {
    s.slow = false
    const t = setTimeout(() => { if (s.status === 'loading') s.slow = true }, SLOW_MS)
    run.finally(() => clearTimeout(t)).catch(() => {}) // the caller handles the error
  }

  // Latest request per list or query: an older response that lands late is dropped.
  const latest = new Map<string, number>()
  let seq = 0

  async function loadList(l: ListState, keepCount = 0) {
    const path = PATHS[l.resource]!
    const first = l.items.length === 0
    if (first) l.status = 'loading'
    const mine = ++seq
    latest.set(l.key, mine)
    const run = (async () => {
      const items: unknown[] = []
      let cursor: string | null = null
      // all: every page. Otherwise one page, or as many as were shown before.
      do {
        const page: Page<unknown> = await api.get<Page<unknown>>(path, { ...l.params, limit: 200, cursor: cursor ?? undefined })
        items.push(...page.items)
        cursor = page.nextCursor
      } while (cursor && (l.all || items.length < keepCount))
      if (latest.get(l.key) !== mine) return
      l.items = items
      l.nextCursor = cursor
      l.status = 'ready'
      l.error = ''
    })()
    withSlowFlag(l, run)
    try {
      await run
    } catch (e) {
      if (latest.get(l.key) !== mine) return
      l.error = message(e)
      if (first) l.status = 'error'
    }
  }

  /** Get (and load once) the list of a resource for these filters. */
  function list<T>(resource: Resource, params: Params = {}, opts: { all?: boolean } = {}): ListState<T> {
    const key = keyOf(resource, params)
    if (!lists[key]) {
      lists[key] = {
        key, resource, params, all: opts.all ?? true, items: [], nextCursor: null,
        status: 'loading', error: '', slow: false, loadingMore: false,
      }
      loadList(lists[key]!)
    }
    return lists[key] as ListState<T>
  }

  async function loadMore(l: ListState) {
    if (!l.nextCursor || l.loadingMore) return
    l.loadingMore = true
    try {
      const page = await api.get<Page<unknown>>(PATHS[l.resource]!, { ...l.params, limit: 200, cursor: l.nextCursor })
      l.items.push(...page.items)
      l.nextCursor = page.nextCursor
    } catch (e) {
      useToasts().error(message(e))
    } finally {
      l.loadingMore = false
    }
  }

  async function loadQuery(q: QueryState) {
    if (q.data === null) q.status = 'loading'
    const mine = ++seq
    latest.set(q.key, mine)
    const run = api.get(q.path, q.query)
    withSlowFlag(q, run)
    try {
      const fresh = await run
      if (latest.get(q.key) !== mine) return
      q.data = fresh
      q.at = Date.now()
      q.status = 'ready'
      q.error = ''
    } catch (e) {
      if (latest.get(q.key) !== mine) return
      q.error = message(e)
      if (q.data === null) q.status = 'error'
    }
  }

  /** A one-off GET, refetched when any of deps changes. */
  function query<T>(path: string, params: Params = {}, deps: Resource[] = []): QueryState<T> {
    const key = keyOf(path, params)
    if (!queries[key]) {
      queries[key] = { key, path, query: params, deps, data: null, status: 'loading', error: '', slow: false, at: 0 }
      loadQuery(queries[key]!)
    }
    return queries[key] as QueryState<T>
  }

  function retry(s: ListState | QueryState) {
    if ('resource' in s) return loadList(s)
    return loadQuery(s)
  }

  /** Refetch everything that shows this resource. */
  function refetch(resource: Resource) {
    const jobs: Promise<unknown>[] = []
    for (const l of Object.values(lists)) {
      if (DEPENDS[l.resource].includes(resource)) jobs.push(loadList(l, l.items.length))
    }
    for (const q of Object.values(queries)) {
      if (q.deps.includes(resource)) jobs.push(loadQuery(q))
    }
    return Promise.all(jobs)
  }

  function refetchAll() {
    for (const l of Object.values(lists)) loadList(l, l.items.length)
    for (const q of Object.values(queries)) loadQuery(q)
    useBadges().refetch()
  }

  // ---- optimistic helpers: each returns an undo function ----

  function snapshot(resource: Resource) {
    const saved = Object.values(lists).filter(l => l.resource === resource).map(l => [l, l.items.slice()] as const)
    return () => { for (const [l, items] of saved) l.items = items }
  }

  function insert<T extends { id: string }>(resource: Resource, item: T, today: string) {
    const undo = snapshot(resource)
    for (const l of Object.values(lists)) {
      if (l.resource !== resource || l.status !== 'ready' || !listMatches(resource, item, l.params, today)) continue
      l.items = sortList(resource, [item, ...l.items.filter(x => hasId(x) && x.id !== item.id)], today)
    }
    return undo
  }

  // Saved id -> the temporary id it replaced, so a row keeps its render key
  // (and its DOM) when the optimistic copy turns into the saved one.
  const renderKeys = new Map<string, string>()
  const rowKey = (id: string) => renderKeys.get(id) ?? id

  /** Swap a temporary item for the saved one in every list. */
  function replace<T extends { id: string }>(resource: Resource, tempId: string, item: T, today: string) {
    // Already brought in by a refetch: a new key now would fade the row out and in.
    if (Object.values(lists).some(l => l.resource === resource && l.items.some(x => hasId(x) && x.id === tempId))) renderKeys.set(item.id, tempId)
    for (const l of Object.values(lists)) {
      if (l.resource !== resource) continue
      const had = l.items.some(x => hasId(x) && x.id === tempId)
      // a refetch may already have brought the saved item in: never hold it twice
      const rest = l.items.filter(x => !(hasId(x) && (x.id === tempId || x.id === item.id)))
      if (had || rest.length !== l.items.length) l.items = sortList(resource, [item, ...rest], today)
    }
  }

  function patch<T>(resource: Resource, id: string, change: Partial<T>, today: string) {
    const undo = snapshot(resource)
    for (const l of Object.values(lists)) {
      if (l.resource !== resource) continue
      const i = l.items.findIndex(x => hasId(x) && x.id === id)
      if (i >= 0) {
        l.items.splice(i, 1, { ...(l.items[i] as object), ...change })
        l.items = sortList(resource, l.items, today)
      }
    }
    return undo
  }

  function remove(resource: Resource, id: string) {
    const undo = snapshot(resource)
    for (const l of Object.values(lists)) {
      if (l.resource === resource) l.items = l.items.filter(x => !(hasId(x) && x.id === id))
    }
    return undo
  }

  return { lists, queries, list, loadMore, query, retry, refetch, refetchAll, insert, replace, patch, remove, rowKey }
})
