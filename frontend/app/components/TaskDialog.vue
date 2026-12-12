<script setup lang="ts">
// Edit a task and the sessions that make up its time.
import type { Goal, Page, Task, TaskSession } from '~/types'
import { ApiFailure } from '~/composables/useApi'
import { atOnOrAfter, clockTime, formatDuration } from '~/utils/time'
import { toDay } from '~/utils/dates'

const props = defineProps<{ taskId: string }>()
const open = defineModel<boolean>('open', { required: true })
const data = useData()
const actions = useActions()
const me = useMe()
const task = data.query<Task>(`/api/tasks/${props.taskId}`, {}, ['tasks'])
const sessions = data.query<Page<TaskSession>>(`/api/tasks/${props.taskId}/sessions`, {}, ['tasks'])
const goals = data.list<Goal>('goals', { status: 'active' })

const form = reactive({ title: '', tags: [] as string[], goalId: '', estimate: '' })
// Filled once per opening: later news about the task must not undo what is being typed.
let filled = false
function fill() {
  const t = task.data
  if (!t || filled) return
  filled = true
  Object.assign(form, { title: t.title, tags: [...t.tags], goalId: t.goalId ?? '', estimate: t.estimateMin ? String(t.estimateMin) : '' })
}
watch(() => task.data, fill, { immediate: true })
watch(open, (o) => { if (o) { filled = false; fill() } })
const titleError = ref('')
async function save() {
  titleError.value = form.title.trim() ? '' : 'Required'
  if (titleError.value) return
  const saved = await actions.updateTask(props.taskId, {
    title: form.title, tags: form.tags, goalId: form.goalId || null, estimateMin: form.estimate ? Number(form.estimate) : null,
  }).catch(() => undefined)
  if (saved) open.value = false
}

// sessions: shown as date + local times; an end before the start means the next day
const day = (iso: string) => toDay(new Date(iso))
const toIso = (d: string, hhmm: string) => new Date(`${d}T${hhmm}`).toISOString()
const errors = reactive(new Map<string, string>())
function message(e: unknown, field = 'endedAt') {
  if (e instanceof ApiFailure) return e.fields[field] ?? e.fields.startedAt ?? e.message
  return 'Something went wrong. Try again.'
}
async function changeSession(s: TaskSession, part: 'date' | 'from' | 'to', value: string) {
  if (!value) return
  const d = part === 'date' ? value : day(s.startedAt)
  const from = part === 'from' ? value : clockTime(s.startedAt)
  const startedAt = toIso(d, from)
  const change: { startedAt: string; endedAt?: string } = { startedAt }
  if (s.endedAt) change.endedAt = atOnOrAfter(startedAt, part === 'to' ? value : clockTime(s.endedAt)) ?? s.endedAt
  errors.delete(s.id)
  try {
    await actions.updateSession(s.id, change)
  } catch (e) {
    errors.set(s.id, message(e))
  }
}
const add = reactive({ date: '', from: '', to: '' })
watch(open, (o) => { if (o) Object.assign(add, { date: me.today, from: '', to: '' }) }, { immediate: true })
async function addTime() {
  errors.delete('add')
  if (!add.from || !add.to) return void errors.set('add', 'Give a start and an end')
  const startedAt = toIso(add.date, add.from)
  const endedAt = atOnOrAfter(startedAt, add.to)!
  try {
    await actions.addSession(props.taskId, startedAt, endedAt)
    Object.assign(add, { from: '', to: '' })
  } catch (e) {
    errors.set('add', message(e))
  }
}
const seconds = (s: TaskSession) => Math.max(0, ((s.endedAt ? Date.parse(s.endedAt) : Date.now()) - Date.parse(s.startedAt)) / 1000)
</script>

<template>
  <AppDialog v-model:open="open" title="Edit task" wide>
    <form class="flex flex-col gap-3" novalidate @submit.prevent="save">
      <div>
        <label for="task-edit-title" class="label">Title</label>
        <input id="task-edit-title" v-model="form.title" class="field" maxlength="200" :aria-invalid="!!titleError">
        <p v-if="titleError" class="field-error">{{ titleError }}</p>
      </div>
      <div class="grid gap-3 sm:grid-cols-[1fr_1fr_120px]">
        <div>
          <label for="task-edit-tags" class="label">Tags</label>
          <TagInput id="task-edit-tags" v-model="form.tags" />
        </div>
        <div>
          <label for="task-edit-goal" class="label">Goal</label>
          <select id="task-edit-goal" v-model="form.goalId" class="field">
            <option value="">No goal</option>
            <option v-for="g in goals.items" :key="g.id" :value="g.id">{{ g.title }}</option>
          </select>
        </div>
        <div>
          <label for="task-edit-estimate" class="label">Estimate (min)</label>
          <input id="task-edit-estimate" v-model="form.estimate" type="number" min="1" max="1440" class="field">
        </div>
      </div>
      <div class="flex justify-end"><button type="submit" class="btn btn-primary">Save</button></div>
    </form>

    <section class="mt-5">
      <h3 class="font-semibold mb-2">Time</h3>
      <ul class="flex flex-col divide-y divide-line">
        <li v-for="s in sessions.data?.items ?? []" :key="s.id" class="py-2">
          <div class="flex flex-wrap items-center gap-2">
            <input type="date" class="field w-[150px]" :value="day(s.startedAt)" aria-label="Date" @change="changeSession(s, 'date', ($event.target as HTMLInputElement).value)">
            <input type="time" class="field w-[110px]" :value="clockTime(s.startedAt)" aria-label="From" @change="changeSession(s, 'from', ($event.target as HTMLInputElement).value)">
            <span class="meta">to</span>
            <input v-if="s.endedAt" type="time" class="field w-[110px]" :value="clockTime(s.endedAt)" aria-label="To" @change="changeSession(s, 'to', ($event.target as HTMLInputElement).value)">
            <span v-else class="meta w-[110px]">running</span>
            <span class="meta flex-1">{{ formatDuration(seconds(s)) }}</span>
            <button v-if="s.endedAt" type="button" class="btn btn-quiet" @click="actions.deleteSession(s.id).catch(() => {})">Delete</button>
          </div>
          <p v-if="errors.has(s.id)" class="field-error">{{ errors.get(s.id) }}</p>
        </li>
      </ul>
      <form class="flex flex-wrap items-center gap-2 mt-3" @submit.prevent="addTime">
        <input v-model="add.date" type="date" class="field w-[150px]" aria-label="Date" required>
        <input v-model="add.from" type="time" class="field w-[110px]" aria-label="From" required>
        <span class="meta">to</span>
        <input v-model="add.to" type="time" class="field w-[110px]" aria-label="To" required>
        <button type="submit" class="btn btn-secondary">Add time</button>
      </form>
      <p v-if="errors.has('add')" class="field-error">{{ errors.get('add') }}</p>
    </section>
  </AppDialog>
</template>
