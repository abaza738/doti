<script setup lang="ts">
import type { LogEntry, Person } from '~/types'
import { isTemp } from '~/composables/useActions'
import { logEntrySchema, check } from '~/utils/schemas'

const props = defineProps<{ entry: LogEntry; people: Map<string, Person>; compact?: boolean }>()
const actions = useActions()
const editing = ref(false)
const creatingPerson = ref(false)
const draft = reactive({ text: '', date: '', personIds: [] as string[], tags: [] as string[] })
const errors = ref<Record<string, string>>({})
const savingWin = ref(false)
const textInput = ref<HTMLInputElement>()
const tagInput = ref<{ commit: () => void }>()
const editButton = ref<HTMLButtonElement>()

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
  nextTick(() => editButton.value?.focus())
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
  try {
    await actions.updateLogEntry(props.entry.id, r.data)
  } catch { /* reverted */ }
}

async function saveWin() {
  savingWin.value = true
  try {
    await actions.saveAsWin(props.entry)
  } catch { /* reverted */ } finally {
    savingWin.value = false
  }
}
</script>

<template>
  <li :id="`item-${entry.id}`" class="rounded-control -mx-2 px-2 py-3">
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
    <div v-else class="flex flex-col sm:flex-row sm:items-start gap-2 sm:gap-4">
      <div class="flex-1 min-w-0">
        <p class="break-words">{{ entry.text }}</p>
        <div v-if="entry.tags.length || entry.personIds.length" class="flex flex-wrap gap-1 mt-1.5">
          <NuxtLink v-for="pid in entry.personIds" :key="pid" :to="`/people/${pid}`" class="chip text-ink">{{ people.get(pid)?.name ?? '...' }}</NuxtLink>
          <span v-for="t in entry.tags" :key="t" class="chip">#{{ t }}</span>
        </div>
      </div>
      <div v-if="!compact" class="flex items-center gap-1 shrink-0 -ml-2 sm:ml-0">
        <button class="btn btn-quiet" :disabled="saved || pending || savingWin" @click="saveWin">
          {{ saved ? 'Saved as win' : 'Save as win' }}
        </button>
        <button ref="editButton" class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Edit entry" @click="edit">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M10.5 2.5l3 3L6 13H3v-3z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
        </button>
        <button class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Delete entry" @click="actions.deleteLogEntry(entry.id)">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
        </button>
      </div>
      <slot name="actions" />
    </div>
  </li>
</template>
