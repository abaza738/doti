<script setup lang="ts">
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import type { Commitment } from '~/types'
import { isTemp } from '~/composables/useActions'
import { commitmentSchema, check, sources } from '~/utils/schemas'
import { dueLabel, isOverdue } from '~/utils/dates'

const props = withDefaults(defineProps<{ c: Commitment; showPerson?: boolean; menu?: boolean }>(), { showPerson: true, menu: true })
const actions = useActions()
const me = useMe()
const editing = ref(false)
const draft = reactive({ personIds: [] as string[], text: '', direction: 'i_owe' as Commitment['direction'], dueDate: '', source: '' })
const errors = ref<Record<string, string>>({})
const textInput = ref<HTMLInputElement>()
const creatingPerson = ref(false)

const closed = computed(() => props.c.status !== 'open')
const overdue = computed(() => props.c.status === 'open' && isOverdue(props.c.dueDate, me.today))
const pending = computed(() => isTemp(props.c.id))

function toggle(e: Event) {
  const checked = (e.target as HTMLInputElement).checked
  actions.setCommitmentStatus(props.c, checked ? 'done' : 'open').catch(() => {})
}

function edit() {
  Object.assign(draft, { personIds: [props.c.personId], text: props.c.text, direction: props.c.direction, dueDate: props.c.dueDate ?? '', source: props.c.source ?? '' })
  errors.value = {}
  editing.value = true
  nextTick(() => textInput.value?.focus())
}

async function save() {
  if (creatingPerson.value) return
  const r = check(commitmentSchema, { ...draft, personId: draft.personIds[0] ?? '' })
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  editing.value = false
  try {
    await actions.updateCommitment(props.c.id, r.data)
  } catch { /* reverted */ }
}
</script>

<template>
  <li :id="`item-${c.id}`" class="rounded-control -mx-2 px-2 py-2.5">
    <form v-if="editing" class="flex flex-col gap-2" novalidate @submit.prevent="save" @keydown.esc.prevent="editing = false">
      <input ref="textInput" v-model="draft.text" class="field" maxlength="1000" aria-label="Commitment" :aria-invalid="!!errors.text">
      <p v-if="errors.text" class="field-error">{{ errors.text }}</p>
      <div class="grid gap-2 sm:grid-cols-2">
        <PersonPicker v-model="draft.personIds" v-model:creating="creatingPerson" :multiple="false" placeholder="Person" />
        <select v-model="draft.direction" class="field" aria-label="Direction">
          <option value="i_owe">I owe them</option>
          <option value="they_owe">They owe me</option>
        </select>
        <input v-model="draft.dueDate" type="date" class="field" aria-label="Due date">
        <select v-model="draft.source" class="field" aria-label="Source">
          <option value="">No source</option>
          <option v-for="s in sources" :key="s" :value="s">{{ s }}</option>
        </select>
      </div>
      <div class="flex gap-2 justify-end">
        <button type="button" class="btn btn-secondary" @click="editing = false">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="creatingPerson">Save</button>
      </div>
    </form>
    <div v-else class="flex items-start gap-3">
      <label class="shrink-0 w-[var(--h-control)] h-[var(--h-control)] -my-2 -ml-2 grid place-items-center cursor-pointer">
        <input
          type="checkbox" class="w-[18px] h-[18px] accent-[var(--ink)] cursor-pointer" :checked="c.status === 'done'"
          :disabled="pending || c.status === 'dropped'" @change="toggle"
        >
        <span class="sr-only">Done: {{ c.text }}</span>
      </label>
      <div class="flex-1 min-w-0">
        <p class="break-words" :class="closed && 'line-through text-muted'">{{ c.text }}</p>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 mt-0.5 meta">
          <NuxtLink v-if="showPerson" :to="`/people/${c.personId}`" class="text-ink hover:underline">{{ c.personName }}</NuxtLink>
          <span v-if="c.dueDate && !closed" :class="overdue || c.dueDate === me.today ? 'overdue' : ''">{{ dueLabel(c.dueDate, me.today) }}</span>
          <span v-if="c.status === 'dropped'" class="chip">dropped</span>
          <span v-if="c.source" class="chip">{{ c.source }}</span>
        </div>
        <slot name="below" />
      </div>
      <slot name="actions" />
      <DropdownMenuRoot v-if="menu">
        <DropdownMenuTrigger class="btn btn-quiet btn-icon shrink-0 -my-2" :disabled="pending" :aria-label="`Actions for ${c.text}`">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="3.5" cy="8" r="1.3" fill="currentColor" /><circle cx="8" cy="8" r="1.3" fill="currentColor" /><circle cx="12.5" cy="8" r="1.3" fill="currentColor" /></svg>
        </DropdownMenuTrigger>
        <DropdownMenuPortal>
          <DropdownMenuContent class="menu" align="end" :side-offset="4">
            <DropdownMenuItem class="menu-item" @select="edit">Edit</DropdownMenuItem>
            <DropdownMenuItem v-if="c.status === 'open'" class="menu-item" @select="actions.setCommitmentStatus(c, 'dropped').catch(() => {})">Mark as dropped</DropdownMenuItem>
            <DropdownMenuItem v-else class="menu-item" @select="actions.setCommitmentStatus(c, 'open').catch(() => {})">Reopen</DropdownMenuItem>
            <DropdownMenuItem class="menu-item" @select="actions.deleteCommitment(c.id)">Delete</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenuPortal>
      </DropdownMenuRoot>
    </div>
  </li>
</template>
