<script setup lang="ts">
import type { LogEntry, Person } from '~/types'
import { isTemp } from '~/composables/useActions'
import { logEntrySchema, check } from '~/utils/schemas'
import { formatDuration } from '~/utils/time'

const props = defineProps<{ entry: LogEntry; people: Map<string, Person>; compact?: boolean }>()
const actions = useActions()
const editing = ref(false)
const creatingPerson = ref(false)
const draft = reactive({ text: '', date: '', personIds: [] as string[], tags: [] as string[] })
const errors = ref<Record<string, string>>({})
const savingWin = ref(false)
const textInput = ref<HTMLInputElement>()
const tagInput = ref<{ commit: () => void }>()
const row = ref<HTMLLIElement>()
keepRowFocus(row)

const saved = computed(() => !!props.entry.winId)
const pending = computed(() => isTemp(props.entry.id))

function edit() {
  Object.assign(draft, { text: props.entry.text, date: props.entry.date, personIds: [...props.entry.personIds], tags: [...props.entry.tags] })
  errors.value = {}
  editing.value = true
  nextTick(() => textInput.value?.focus())
}

function cancel() {
  editing.value = false
  nextTick(() => row.value?.focus())
}

async function save() {
  if (creatingPerson.value) return
  tagInput.value?.commit()
  const r = check(logEntrySchema, draft)
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  editing.value = false
  nextTick(() => row.value?.focus())
  try {
    await actions.updateLogEntry(props.entry.id, r.data)
  } catch { /* reverted */ }
}

function remove() {
  actions.deleteLogEntry(props.entry.id).catch(() => {})
}

async function saveWin() {
  if (saved.value || pending.value || savingWin.value) return
  savingWin.value = true
  try {
    await actions.saveAsWin(props.entry)
  } catch { /* reverted */ } finally {
    savingWin.value = false
  }
}

const ready = (fn: () => void) => () => { if (!pending.value) fn() }
const onKey = rowKeys({ e: ready(edit), Enter: ready(edit), x: ready(remove), w: saveWin })
</script>

<template>
  <li
    :id="`item-${entry.id}`" ref="row" class="rounded-control -mx-2 px-2 py-0.5"
    v-bind="compact || editing ? {} : { 'data-row': '', 'tabindex': -1 }" @keydown="!compact && !editing && onKey($event)"
  >
    <form v-if="editing" class="flex flex-col gap-2" novalidate @submit.prevent="save" @keydown.esc.prevent="cancel">
      <label :for="`edit-text-${entry.id}`" class="sr-only">Text</label>
      <input :id="`edit-text-${entry.id}`" ref="textInput" v-model="draft.text" class="field" maxlength="1000" :aria-invalid="!!errors.text">
      <p v-if="errors.text" class="field-error">{{ errors.text }}</p>
      <div class="grid gap-2 sm:grid-cols-[170px_1fr_1fr]">
        <input v-model="draft.date" type="date" class="field" aria-label="Date">
        <PersonPicker v-model="draft.personIds" v-model:creating="creatingPerson" />
        <TagInput ref="tagInput" v-model="draft.tags" />
      </div>
      <div class="flex gap-2 justify-end">
        <button type="button" class="btn btn-secondary" @click="cancel">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="creatingPerson">Save</button>
      </div>
    </form>
    <div v-else class="flex flex-col sm:flex-row sm:items-start gap-1 sm:gap-3">
      <div class="flex-1 min-w-0 flex flex-wrap items-baseline gap-x-2 gap-y-1 py-1.5">
        <p class="break-words min-w-0">{{ entry.text }}</p>
        <NuxtLink v-for="pid in entry.personIds" :key="pid" :to="`/people/${pid}`" class="chip text-ink">{{ people.get(pid)?.name ?? '...' }}</NuxtLink>
        <span v-for="t in entry.tags" :key="t" class="chip">#{{ t }}</span>
        <span v-if="entry.taskSeconds" class="meta">{{ formatDuration(entry.taskSeconds) }}</span>
      </div>
      <div v-if="!compact" class="row-actions flex items-center shrink-0 -ml-2 sm:ml-0">
        <button class="btn btn-quiet" :disabled="saved || pending || savingWin" title="Save as win (W)" @click="saveWin">
          {{ saved ? 'Saved as win' : 'Save as win' }}
        </button>
        <button class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Edit entry" title="Edit (E)" @click="edit">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M10.5 2.5l3 3L6 13H3v-3z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
        </button>
        <button class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Delete entry" title="Delete (X)" @click="remove">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
        </button>
      </div>
      <slot name="actions" />
    </div>
  </li>
</template>
