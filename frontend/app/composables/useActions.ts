import type {
  Checkin, Commitment, CommitmentInput, Goal, GoalInput, LogEntry, LogEntryInput, Person, PersonInput,
  Resource, Task, TaskInput, TaskPatch, TaskSession, TaskStatus, TaskTransition, WeeklyReview, Win, WinInput,
} from '~/types'
import { ApiFailure } from '~/composables/useApi'

const tempId = () => 'tmp-' + crypto.randomUUID()
export const isTemp = (id: string) => id.startsWith('tmp-')

// Task writes go out one at a time, in the order they were made. Pressing the
// same button twice while the first press is pending does nothing.
let taskQueue: Promise<unknown> = Promise.resolve()
const inFlight = new Set<string>()

/** Every write in the app. Each shows its result at once, then syncs with
 * the API; on failure it reverts and shows the API's message. Either way it
 * then reads its list again: a list requested before the write can arrive
 * after it, and the live update that would repair that can be missed. */
export function useActions() {
  const api = useApi()
  const data = useData()
  const toasts = useToasts()
  const badges = useBadges()
  const me = useMe()
  const today = () => me.today
  const now = () => new Date().toISOString()

  /** Revert and say why. With `again`, and when the server may take it next
   * time, the message offers to try again, so what was typed is not lost. */
  function fail(resource: Resource, undo: () => void, e: unknown, again?: () => Promise<unknown>): never {
    undo()
    const status = e instanceof ApiFailure ? e.status : 500
    if (status !== 0) data.refetch(resource) // unreachable: everything is read again once it is back
    const message = e instanceof ApiFailure ? e.message : 'Something went wrong. Try again.'
    if (again && (status === 0 || status === 429 || status >= 500)) toasts.retry(message, () => { again().catch(() => {}) })
    else toasts.error(message)
    throw e
  }

  async function create<T extends { id: string }>(resource: Resource, path: string, draft: T, body: unknown): Promise<T> {
    const undo = data.insert(resource, draft, today())
    try {
      const saved = await api.post<T>(path, body)
      data.replace(resource, draft.id, saved, today())
      data.refetch(resource)
      badges.refetch()
      return saved
    } catch (e) {
      fail(resource, undo, e, () => create(resource, path, draft, body))
    }
  }

  async function update<T extends { id: string }>(resource: Resource, path: string, id: string, change: Partial<T>, body: unknown = change): Promise<T> {
    const undo = data.patch<T>(resource, id, change, today())
    try {
      const saved = await api.patch<T>(path, body)
      data.patch<T>(resource, id, saved, today())
      data.refetch(resource)
      badges.refetch()
      return saved
    } catch (e) {
      fail(resource, undo, e, () => update(resource, path, id, change, body))
    }
  }

  /** Soft delete with a 6-second "Deleted. Undo" toast. Undo is there at once:
   * pressed early, it waits for the delete to finish. */
  async function softDelete(undo: () => void, path: string, resources: [Resource, ...Resource[]]) {
    const reload = () => Promise.all(resources.map(r => data.refetch(r)))
    const gone = api.del(path)
    const toast = toasts.undo('Deleted.', async () => {
      if (!await gone.then(() => true, () => false)) return // not deleted: reported below
      try {
        await api.post(path + '/restore')
        await reload()
        badges.refetch()
      } catch (e) {
        toasts.error(e instanceof ApiFailure ? e.message : 'Could not undo.')
      }
    })
    try {
      await gone
    } catch (e) {
      toasts.dismiss(toast)
      fail(resources[0], undo, e)
    }
    badges.refetch()
    reload()
  }
  const remove = (resource: Resource, path: string, id: string, also: Resource[] = []) =>
    softDelete(data.remove(resource, id), path, [resource, ...also])

  // ---- log ----
  function createLogEntry(input: LogEntryInput) {
    const draft: LogEntry = {
      id: tempId(), date: input.date, text: input.text, tags: input.tags ?? [], personIds: input.personIds ?? [],
      winId: null, taskId: null, taskSeconds: 0, createdAt: now(), updatedAt: now(),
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
      data.refetch('log-entries')
      data.refetch('wins')
      celebrate()
      return win
    } catch (e) {
      fail('log-entries', undo, e, () => saveAsWin(entry, extra))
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
    if (status === 'done') celebrate()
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
  async function updateGoal(id: string, change: Partial<GoalInput>) {
    const g = await update<Goal>('goals', `/api/goals/${id}`, id, change as Partial<Goal>)
    if (change.status === 'achieved') celebrate()
    return g
  }
  const deleteGoal = (id: string) => remove('goals', `/api/goals/${id}`, id, ['wins'])

  async function reorderGoals(goals: Goal[]) {
    const undos = goals.map((g, i) => data.patch<Goal>('goals', g.id, { sortOrder: i }, today()))
    try {
      await api.post('/api/goals/reorder', { ids: goals.map(g => g.id) })
      data.refetch('goals')
    } catch (e) {
      fail('goals', () => undos.reverse().forEach(u => u()), e)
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
      fail('goals', undo, e, () => checkIn(goal, text, month))
    }
  }

  async function updateCheckin(goal: Goal, checkin: Checkin, text: string) {
    const undo = data.patch<Goal>('goals', goal.id, { checkins: goal.checkins.map(c => (c.id === checkin.id ? { ...c, text } : c)) }, today())
    try {
      await api.patch(`/api/goals/${goal.id}/checkins/${checkin.id}`, { text })
      data.refetch('goals')
    } catch (e) {
      fail('goals', undo, e, () => updateCheckin(goal, checkin, text))
    }
  }

  function deleteCheckin(goal: Goal, checkin: Checkin) {
    const undo = data.patch<Goal>('goals', goal.id, { checkins: goal.checkins.filter(c => c.id !== checkin.id) }, today())
    return softDelete(undo, `/api/goals/${goal.id}/checkins/${checkin.id}`, ['goals'])
  }

  // ---- wins ----
  function createWin(input: WinInput) {
    const draft: Win = {
      id: tempId(), text: input.text, date: input.date, impact: input.impact ?? null, goalId: input.goalId ?? null,
      logEntryId: input.logEntryId ?? null, tags: input.tags ?? [], createdAt: now(), updatedAt: now(),
    }
    const p = create<Win>('wins', '/api/wins', draft, input)
    p.then(() => { data.refetch('goals'); celebrate() }).catch(() => {})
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
      celebrate()
      return r
    } catch (e) {
      fail('weekly-reviews', () => {}, e)
    }
  }

  // ---- tasks ----
  // ponytail: task writes wait for the API, then refetch. One change can move
  // several tasks (start pauses the running one), so there is nothing simple
  // to patch optimistically. Make them optimistic if the round trip shows.
  async function taskWrite<T>(run: () => Promise<T>, opts: { key?: string; also?: Resource[]; again?: () => Promise<unknown> } = {}): Promise<T | undefined> {
    const { key, also = [], again } = opts
    if (key && inFlight.has(key)) return
    if (key) inFlight.add(key)
    const mine = taskQueue.then(run)
    taskQueue = mine.catch(() => {})
    const reload = () => Promise.all((['tasks', 'clock', ...also] as Resource[]).map(x => data.refetch(x)))
    try {
      const r = await mine
      await reload()
      badges.refetch()
      return r
    } catch (e) {
      if (!(e instanceof ApiFailure && e.status === 0)) data.refetch('clock') // fail reads the tasks again
      fail('tasks', () => {}, e, again)
    } finally {
      if (key) inFlight.delete(key)
    }
  }

  const addTask = (input: TaskInput): Promise<Task | undefined> =>
    taskWrite(() => api.post<Task>('/api/tasks', input), { again: () => addTask(input) })
  const updateTask = (id: string, change: TaskPatch): Promise<Task | undefined> =>
    taskWrite(() => api.patch<Task>(`/api/tasks/${id}`, change), { again: () => updateTask(id, change) })
  // Trying again counts from when the button was pressed, not from when it got through.
  function transitionTask(id: string, to: TaskStatus, extra: Omit<TaskTransition, 'to'> = {}): Promise<Task | undefined> {
    const pressed = { at: serverTime(), ...extra }
    return taskWrite(() => api.post<Task>(`/api/tasks/${id}/transition`, { to, ...extra }), {
      key: `${id}:${to}`, also: extra.log ? ['log-entries'] : [], again: () => transitionTask(id, to, pressed),
    })
  }
  /** Onto today's list, from parked or from an earlier day. */
  const moveToToday = (t: Task) => (t.status === 'open' ? updateTask(t.id, { plannedFor: today() }) : transitionTask(t.id, 'open'))
  function clock(way: 'in' | 'out', at?: string): Promise<unknown> {
    const pressed = at ?? serverTime()
    return taskWrite(() => api.post(`/api/clock/${way}`, at ? { at } : {}), { key: `clock:${way}`, again: () => clock(way, pressed) })
  }
  const clockIn = (at?: string) => clock('in', at)
  const clockOut = (at?: string) => clock('out', at)
  const deleteTask = (id: string) => remove('tasks', `/api/tasks/${id}`, id, ['clock'])
  const reorderTasks = (ids: string[]) => taskWrite(() => api.post('/api/tasks/reorder', { ids }))
  /** Session writes throw instead of toasting, so the dialog can show the field error on its row. */
  async function addSession(taskId: string, startedAt: string, endedAt: string) {
    const s = await api.post<TaskSession>(`/api/tasks/${taskId}/sessions`, { startedAt, endedAt })
    await data.refetch('tasks')
    return s
  }
  async function updateSession(id: string, change: { startedAt?: string; endedAt?: string }) {
    const s = await api.patch<TaskSession>(`/api/task-sessions/${id}`, change)
    await data.refetch('tasks')
    return s
  }
  const deleteSession = (id: string) => remove('tasks', `/api/task-sessions/${id}`, id)

  return {
    addTask, updateTask, transitionTask, moveToToday, clockIn, clockOut, deleteTask, reorderTasks, addSession, updateSession, deleteSession,
    createLogEntry, updateLogEntry, deleteLogEntry, saveAsWin,
    createPerson, updatePerson, deletePerson,
    createCommitment, updateCommitment, setCommitmentStatus, deleteCommitment,
    createGoal, updateGoal, deleteGoal, reorderGoals, checkIn, updateCheckin, deleteCheckin,
    createWin, updateWin, deleteWin, completeReview,
  }
}
