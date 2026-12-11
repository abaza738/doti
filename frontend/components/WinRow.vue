<script setup lang="ts">
import type { Goal, Win } from '~/types'
import { isTemp } from '~/composables/useActions'
import { winSchema, check } from '~/utils/schemas'
import { formatDay } from '~/utils/dates'

const props = defineProps<{ win: Win; goals: Goal[] }>()
const actions = useActions()
const me = useMe()
const editing = ref(false)
const draft = reactive({ text: '', impact: '', date: '', goalId: '', tags: [] as string[] })
const errors = ref<Record<string, string>>({})
const pending = computed(() => isTemp(props.win.id))
const tagInput = ref<{ commit: () => void }>()

function edit() {
  Object.assign(draft, { text: props.win.text, impact: props.win.impact ?? '', date: props.win.date, goalId: props.win.goalId ?? '', tags: [...props.win.tags] })
  errors.value = {}
  editing.value = true
}
async function save() {
  tagInput.value?.commit()
  const r = check(winSchema, draft)
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  editing.value = false
  await actions.updateWin(props.win.id, r.data).catch(() => {})
}
function relink(e: Event) {
  const goalId = (e.target as HTMLSelectElement).value || null
  actions.updateWin(props.win.id, { goalId }).catch(() => {})
}
</script>

<template>
  <li :id="`item-${win.id}`" class="rounded-control -mx-2 px-2 py-3">
    <form v-if="editing" class="flex flex-col gap-2" novalidate @submit.prevent="save" @keydown.esc.prevent="editing = false">
      <input v-model="draft.text" class="field" maxlength="1000" aria-label="Win" :aria-invalid="!!errors.text" autofocus>
      <p v-if="errors.text" class="field-error">{{ errors.text }}</p>
      <input v-model="draft.impact" class="field" maxlength="1000" aria-label="Impact" placeholder="Impact">
      <div class="grid gap-2 sm:grid-cols-[170px_1fr]">
        <input v-model="draft.date" type="date" class="field" aria-label="Date">
        <TagInput ref="tagInput" v-model="draft.tags" />
      </div>
      <div class="flex gap-2 justify-end">
        <button type="button" class="btn btn-secondary" @click="editing = false">Cancel</button>
        <button type="submit" class="btn btn-primary">Save</button>
      </div>
    </form>
    <div v-else class="flex flex-col sm:flex-row gap-2 sm:gap-4">
      <div class="flex-1 min-w-0">
        <p class="break-words">{{ win.text }}</p>
        <p v-if="win.impact" class="text-muted break-words">{{ win.impact }}</p>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 mt-1 meta">
          <span>{{ formatDay(win.date, me.today) }}</span>
          <NuxtLink v-if="win.logEntryId" :to="`/log?highlight=${win.logEntryId}`" class="text-ink hover:underline">From log</NuxtLink>
          <span v-for="t in win.tags" :key="t" class="chip">#{{ t }}</span>
        </div>
      </div>
      <div class="flex items-center gap-1 shrink-0">
        <select class="field !h-9 !w-[180px] text-meta" :value="win.goalId ?? ''" :disabled="pending" aria-label="Goal" @change="relink">
          <option value="">No goal</option>
          <option v-for="g in goals" :key="g.id" :value="g.id">{{ g.title }}</option>
        </select>
        <button class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Edit win" @click="edit">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M10.5 2.5l3 3L6 13H3v-3z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
        </button>
        <button class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Delete win" @click="actions.deleteWin(win.id)">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
        </button>
      </div>
    </div>
  </li>
</template>
