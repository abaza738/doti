import type {
  Checkin, Commitment, CommitmentInput, Goal, GoalInput, LogEntry, LogEntryInput, Person, PersonInput,
  Resource, WeeklyReview, Win, WinInput,
} from '~/types'
import { ApiFailure } from '~/composables/useApi'

const tempId = () => 'tmp-' + crypto.randomUUID()
export const isTemp = (id: string) => id.startsWith('tmp-')

/** Every write in the app. Each shows its result at once, then syncs with
 * the API; on failure it reverts and shows the API's message. */
export function useActions() {
  const api = useApi()
  const data = useData()
  const toasts = useToasts()
  const badges = useBadges()
  const me = useMe()
  const today = () => me.today
  const now = () => new Date().toISOString()

  function fail(undo: () => void, e: unknown): never {
    undo()
    toasts.error(e instanceof ApiFailure ? e.message : 'Something went wrong. Try again.')
    throw e
  }

  async function create<T extends { id: string }>(resource: Resource, path: string, draft: T, body: unknown): Promise<T> {
    const undo = data.insert(resource, draft, today())
    try {
      const saved = await api.post<T>(path, body)
      data.replace(resource, draft.id, saved, today())
      badges.refetch()
      return saved
    } catch (e) {
      fail(undo, e)
    }
  }

  async function update<T extends { id: string }>(resource: Resource, path: string, id: string, change: Partial<T>, body: unknown = change): Promise<T> {
    const undo = data.patch<T>(resource, id, change, today())
    try {
      const saved = await api.patch<T>(path, body)
      data.patch<T>(resource, id, saved, today())
      badges.refetch()
      return saved
    } catch (e) {
      fail(undo, e)
    }
  }

  /** Soft delete with a 6-second "Deleted. Undo" toast. */
  async function remove(resource: Resource, path: string, id: string, also: Resource[] = []) {
    const undo = data.remove(resource, id)
    try {
      await api.del(path)
    } catch (e) {
      fail(undo, e)
    }
    badges.refetch()
    also.forEach(r => data.refetch(r))
    toasts.undo('Deleted.', async () => {
      try {
        await api.post(path + '/restore')
        await Promise.all([resource, ...also].map(r => data.refetch(r)))
        badges.refetch()
      } catch (e) {
        toasts.error(e instanceof ApiFailure ? e.message : 'Could not undo.')
      }
    })
  }

  // ---- log ----
  function createLogEntry(input: LogEntryInput) {
    const draft: LogEntry = {
      id: tempId(), date: input.date, text: input.text, tags: input.tags ?? [], personIds: input.personIds ?? [],
      winId: null, createdAt: now(), updatedAt: now(),
    }
    return create<LogEntry>('log-entries', '/api/log-entries', draft, input)
  }
  const updateLogEntry = (id: string, change: Partial<LogEntryInput>) =>
    update<LogEntry>('log-entries', `/api/log-entries/${id}`, id, change as Partial<LogEntry>)
  const deleteLogEntry = (id: string) => remove('log-entries', `/api/log-entries/${id}`, id, ['wins'])

  async function saveAsWin(entry: LogEntry, extra: { goalId?: string | null; impact?: string | null } = {}) {
    const undo = data.patch<LogEntry>('log-entries', entry.id, { winId: tempId() }, today())
    try {
      const win = await api.post<Win>(`/api/log-entries/${entry.id}/win`, extra)
      data.patch<LogEntry>('log-entries', entry.id, { winId: win.id }, today())
      data.insert('wins', win, today())
      data.refetch('goals')
      return win
    } catch (e) {
      fail(undo, e)
    }
  }

  // ---- people ----
  function createPerson(input: PersonInput) {
    const draft: Person = {
      id: tempId(), name: input.name, role: input.role ?? null, notes: input.notes ?? null, archived: false,
      openIOwe: 0, openTheyOwe: 0, createdAt: now(), updatedAt: now(),
    }
    return create<Person>('people', '/api/people', draft, input)
  }
  const updatePerson = (id: string, change: Partial<PersonInput>) =>
    update<Person>('people', `/api/people/${id}`, id, change as Partial<Person>)
  const deletePerson = (id: string) => remove('people', `/api/people/${id}`, id, ['log-entries'])

  // ---- commitments ----
  function createCommitment(input: CommitmentInput, personName: string) {
    const draft: Commitment = {
      id: tempId(), personId: input.personId, personName, direction: input.direction ?? 'i_owe', text: input.text,
      dueDate: input.dueDate ?? null, status: 'open', completedAt: null, source: input.source ?? null, notes: input.notes ?? null,
      createdAt: now(), updatedAt: now(),
    }
    const p = create<Commitment>('commitments', '/api/commitments', draft, input)
    p.then(() => data.refetch('people')).catch(() => {})
    return p
  }
  const updateCommitment = (id: string, change: Partial<CommitmentInput>) =>
    update<Commitment>('commitments', `/api/commitments/${id}`, id, change as Partial<Commitment>)

  /** Done or dropped, with Undo; open reopens. */
  async function setCommitmentStatus(c: Commitment, status: Commitment['status']) {
    const completedAt = status === 'open' ? null : now()
    await update<Commitment>('commitments', `/api/commitments/${c.id}`, c.id, { status, completedAt }, { status })
    if (status !== 'open') {
      toasts.undo(status === 'done' ? 'Marked done.' : 'Dropped.', () => setCommitmentStatus({ ...c, status }, 'open').catch(() => {}))
    }
  }
  const deleteCommitment = (id: string) => remove('commitments', `/api/commitments/${id}`, id, ['people'])

  // ---- goals ----
  function createGoal(input: GoalInput) {
    const draft: Goal = {
      id: tempId(), title: input.title, description: input.description ?? null, status: 'active',
      targetDate: input.targetDate ?? null, sortOrder: 1e6, winCount: 0, checkins: [], createdAt: now(), updatedAt: now(),
    }
    return create<Goal>('goals', '/api/goals', draft, input)
  }
  const updateGoal = (id: string, change: Partial<GoalInput>) => update<Goal>('goals', `/api/goals/${id}`, id, change as Partial<Goal>)
  const deleteGoal = (id: string) => remove('goals', `/api/goals/${id}`, id, ['wins'])

  async function reorderGoals(goals: Goal[]) {
    const undos = goals.map((g, i) => data.patch<Goal>('goals', g.id, { sortOrder: i }, today()))
    try {
      await api.post('/api/goals/reorder', { ids: goals.map(g => g.id) })
    } catch (e) {
      fail(() => undos.reverse().forEach(u => u()), e)
    }
  }

  /** Upsert this month's (or the given month's) check-in. */
  async function checkIn(goal: Goal, text: string, month: string) {
    const existing = goal.checkins.find(c => c.month === month)
    const draft: Checkin = existing
      ? { ...existing, text }
      : { id: tempId(), goalId: goal.id, month, text, createdAt: now(), updatedAt: now() }
    const checkins = [draft, ...goal.checkins.filter(c => c.month !== month)].sort((a, b) => (a.month < b.month ? 1 : -1))
    const undo = data.patch<Goal>('goals', goal.id, { checkins }, today())
    try {
      await api.post<Checkin>(`/api/goals/${goal.id}/checkins`, { text, month })
      await data.refetch('goals')
      badges.refetch()
    } catch (e) {
      fail(undo, e)
    }
  }

  async function updateCheckin(goal: Goal, checkin: Checkin, text: string) {
    const undo = data.patch<Goal>('goals', goal.id, { checkins: goal.checkins.map(c => (c.id === checkin.id ? { ...c, text } : c)) }, today())
    try {
      await api.patch(`/api/goals/${goal.id}/checkins/${checkin.id}`, { text })
    } catch (e) {
      fail(undo, e)
    }
  }

  async function deleteCheckin(goal: Goal, checkin: Checkin) {
    const path = `/api/goals/${goal.id}/checkins/${checkin.id}`
    const undo = data.patch<Goal>('goals', goal.id, { checkins: goal.checkins.filter(c => c.id !== checkin.id) }, today())
    try {
      await api.del(path)
    } catch (e) {
      fail(undo, e)
    }
    badges.refetch()
    toasts.undo('Deleted.', async () => {
      try {
        await api.post(path + '/restore')
        await data.refetch('goals')
        badges.refetch()
      } catch (e) {
        toasts.error(e instanceof ApiFailure ? e.message : 'Could not undo.')
      }
    })
  }

  // ---- wins ----
  function createWin(input: WinInput) {
    const draft: Win = {
      id: tempId(), text: input.text, date: input.date, impact: input.impact ?? null, goalId: input.goalId ?? null,
      logEntryId: input.logEntryId ?? null, tags: input.tags ?? [], createdAt: now(), updatedAt: now(),
    }
    const p = create<Win>('wins', '/api/wins', draft, input)
    p.then(() => data.refetch('goals')).catch(() => {})
    return p
  }
  async function updateWin(id: string, change: Partial<WinInput>) {
    const w = await update<Win>('wins', `/api/wins/${id}`, id, change as Partial<Win>)
    data.refetch('goals')
    return w
  }
  const deleteWin = (id: string) => remove('wins', `/api/wins/${id}`, id, ['goals', 'log-entries'])

  // ---- weekly review ----
  async function completeReview(weekStart: string, notes: string | null) {
    try {
      const r = await api.post<WeeklyReview>('/api/weekly-reviews', { weekStart, notes })
      await data.refetch('weekly-reviews')
      badges.refetch()
      return r
    } catch (e) {
      fail(() => {}, e)
    }
  }

  return {
    createLogEntry, updateLogEntry, deleteLogEntry, saveAsWin,
    createPerson, updatePerson, deletePerson,
    createCommitment, updateCommitment, setCommitmentStatus, deleteCommitment,
    createGoal, updateGoal, deleteGoal, reorderGoals, checkIn, updateCheckin, deleteCheckin,
    createWin, updateWin, deleteWin, completeReview,
  }
}
