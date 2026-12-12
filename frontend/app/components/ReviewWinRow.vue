<script setup lang="ts">
// A log entry in review step 3: "Save as win" asks for goal and impact first.
import type { Goal, Entry, Person } from '~/types'
import { isTemp } from '~/composables/useActions'

const props = defineProps<{ entry: Entry; goals: Goal[]; people: Map<string, Person> }>()
const actions = useActions()
const open = ref(false)
const goalId = ref('')
const impact = ref('')
const goalSelect = ref<HTMLSelectElement>()

function start() {
  goalId.value = props.goals.find(g => g.id === props.entry.goalId)?.id ?? ''
  open.value = true
  nextTick(() => goalSelect.value?.focus())
}
async function confirm() {
  open.value = false
  await actions.saveAsWin(props.entry, { goalId: goalId.value || null, impact: impact.value.trim() || null }).catch(() => {})
}
</script>

<template>
  <LogEntryRow :entry="entry" :people="people" compact>
    <template #actions>
      <button v-if="!open" class="btn btn-secondary shrink-0" :disabled="!!entry.winId || isTemp(entry.id)" @click="start">
        {{ entry.winId ? 'Saved as win' : 'Save as win' }}
      </button>
    </template>
  </LogEntryRow>
  <form v-if="open" class="grid gap-2 sm:grid-cols-[200px_1fr_auto_auto] pb-3" @submit.prevent="confirm" @keydown.esc.prevent="open = false">
    <select ref="goalSelect" v-model="goalId" class="field" aria-label="Goal">
      <option value="">No goal</option>
      <option v-for="g in goals" :key="g.id" :value="g.id">{{ g.title }}</option>
    </select>
    <input v-model="impact" class="field" placeholder="Impact (optional)" maxlength="1000" aria-label="Impact">
    <button type="button" class="btn btn-secondary" @click="open = false">Cancel</button>
    <button type="submit" class="btn btn-primary">Save win</button>
  </form>
</template>
