<script setup lang="ts">
// Edit an entry, finished or not, and the sessions that make up its time.
import type { Entry, Goal, Page, WorkSession } from '~/types'
import { ApiFailure } from '~/composables/useApi'
import { atOnOrAfter, clockTime, formatDuration, momentAt } from '~/utils/time'
import { todayIn } from '~/utils/dates'
import { check, entrySchema } from '~/utils/schemas'

const props = defineProps<{ entryId: string }>()
const open = defineModel<boolean>('open', { required: true })
const data = useData()
const actions = useActions()
const me = useMe()
const entry = data.query<Entry>(`/api/entries/${props.entryId}`, {}, ['entries'])
const sessions = data.query<Page<WorkSession>>(`/api/entries/${props.entryId}/sessions`, {}, ['entries'])
const goals = data.list<Goal>('goals', { status: 'active' })

const done = computed(() => entry.data?.status === 'done')

const form = reactive({ text: '', date: '', personIds: [] as string[], tags: [] as string[], goalId: '', estimate: '' as number | '', notes: '' })
const creatingPerson = ref(false)
const tagInput = ref<{ commit: () => void }>()
const formErrors = ref<Record<string, string>>({})
// Filled once per opening: later news about the entry must not undo what is being typed.
let filled = false
function fill() {
  const e = entry.data
  if (!e || filled) return
  filled = true
  formErrors.value = {}
  Object.assign(form, {
    text: e.text, date: e.date, personIds: [...e.personIds], tags: [...e.tags], goalId: e.goalId ?? '', estimate: e.estimateMin ?? '', notes: e.notes ?? '',
  })
}
watch(() => entry.data, fill, { immediate: true })
watch(open, (o) => { if (o) { filled = false; fill() } })
async function save() {
  if (creatingPerson.value) return
  tagInput.value?.commit()
  const r = check(entrySchema, { ...form, goalId: form.goalId || null, estimateMin: form.estimate === '' ? null : form.estimate })
  formErrors.value = r.ok ? {} : r.errors
  if (!r.ok) return
  const { date, ...rest } = r.data // unfinished, its day is set by moving it, not here
  if (await actions.updateEntry(props.entryId, done.value ? r.data : rest).catch(() => undefined)) open.value = false
}

// sessions: shown as date + times in the zone from Settings; an end before the start means the next day
const day = (iso: string) => todayIn(me.timeZone, new Date(iso))
const toIso = (d: string, hhmm: string) => momentAt(d, hhmm, me.timeZone)
const errors = reactive(new Map<string, string>())
function message(e: unknown, field = 'endedAt') {
  if (e instanceof ApiFailure) return e.fields[field] ?? e.fields.startedAt ?? e.message
  return 'Something went wrong. Try again.'
}
async function changeSession(s: WorkSession, part: 'date' | 'from' | 'to', value: string) {
  if (!value) return
  const d = part === 'date' ? value : day(s.startedAt)
  const from = part === 'from' ? value : clockTime(s.startedAt, me.timeZone)
  const startedAt = toIso(d, from)
  const change: { startedAt: string; endedAt?: string } = { startedAt }
  if (s.endedAt) change.endedAt = atOnOrAfter(startedAt, part === 'to' ? value : clockTime(s.endedAt, me.timeZone), me.timeZone) ?? s.endedAt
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
  const endedAt = atOnOrAfter(startedAt, add.to, me.timeZone)!
  try {
    await actions.addSession(props.entryId, startedAt, endedAt)
    Object.assign(add, { from: '', to: '' })
  } catch (e) {
    errors.set('add', message(e))
  }
}
const seconds = (s: WorkSession) => Math.max(0, ((s.endedAt ? Date.parse(s.endedAt) : Date.now()) - Date.parse(s.startedAt)) / 1000)
</script>

<template>
  <AppDialog v-model:open="open" :title="done ? 'Edit log entry' : 'Edit task'" wide>
    <form class="flex flex-col gap-3" novalidate @submit.prevent="save">
      <div>
        <label for="entry-text" class="label">Text</label>
        <input id="entry-text" v-model="form.text" class="field" maxlength="1000" :aria-invalid="!!formErrors.text">
        <p v-if="formErrors.text" class="field-error">{{ formErrors.text }}</p>
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label for="entry-people" class="label">People</label>
          <PersonPicker id="entry-people" v-model="form.personIds" v-model:creating="creatingPerson" :invalid="!!formErrors.personIds" />
          <p v-if="formErrors.personIds" class="field-error">{{ formErrors.personIds }}</p>
        </div>
        <div>
          <label for="entry-tags" class="label">Tags</label>
          <TagInput id="entry-tags" ref="tagInput" v-model="form.tags" />
          <p v-if="formErrors.tags" class="field-error">{{ formErrors.tags }}</p>
        </div>
        <div>
          <label for="entry-goal" class="label">Goal</label>
          <select id="entry-goal" v-model="form.goalId" class="field">
            <option value="">No goal</option>
            <option v-for="g in goals.items" :key="g.id" :value="g.id">{{ g.title }}</option>
          </select>
        </div>
        <div v-if="done">
          <label for="entry-date" class="label">Date</label>
          <input id="entry-date" v-model="form.date" type="date" class="field" :aria-invalid="!!formErrors.date">
          <p v-if="formErrors.date" class="field-error">{{ formErrors.date }}</p>
        </div>
        <div v-else>
          <label for="entry-estimate" class="label">Estimate (min)</label>
          <input id="entry-estimate" v-model="form.estimate" type="number" min="1" max="1440" class="field" :aria-invalid="!!formErrors.estimateMin">
          <p v-if="formErrors.estimateMin" class="field-error">{{ formErrors.estimateMin }}</p>
        </div>
      </div>
      <div>
        <label for="entry-notes" class="label">Notes</label>
        <textarea id="entry-notes" v-model="form.notes" class="field" rows="3" maxlength="5000" />
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="open = false">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="creatingPerson">Save</button>
      </div>
    </form>

    <section class="mt-5">
      <h3 class="font-semibold mb-2">Time</h3>
      <ul class="flex flex-col divide-y divide-line">
        <li v-for="s in sessions.data?.items ?? []" :key="s.id" class="py-2">
          <div class="flex flex-wrap items-center gap-2">
            <input type="date" class="field w-[150px]" :value="day(s.startedAt)" aria-label="Date" @change="changeSession(s, 'date', ($event.target as HTMLInputElement).value)">
            <input type="time" class="field w-[110px]" :value="clockTime(s.startedAt, me.timeZone)" aria-label="From" @change="changeSession(s, 'from', ($event.target as HTMLInputElement).value)">
            <span class="meta">to</span>
            <input v-if="s.endedAt" type="time" class="field w-[110px]" :value="clockTime(s.endedAt, me.timeZone)" aria-label="To" @change="changeSession(s, 'to', ($event.target as HTMLInputElement).value)">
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
