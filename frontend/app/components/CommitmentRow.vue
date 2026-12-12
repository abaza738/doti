<script setup lang="ts">
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import type { Commitment } from '~/types'
import { isTemp } from '~/composables/useActions'
import { commitmentSchema, check, sources } from '~/utils/schemas'
import { dueLabel, isOverdue } from '~/utils/dates'

const props = withDefaults(defineProps<{ c: Commitment; showPerson?: boolean; menu?: boolean }>(), { showPerson: true, menu: true })
const actions = useActions()
/** Work on an "I owe" commitment as a task, linked to it. */
async function toTask(start: boolean) {
  const t = await actions.createEntry({ text: props.c.text, commitmentId: props.c.id, personIds: [props.c.personId], status: start ? 'active' : 'open' }).catch(() => undefined)
  if (t) useToasts().info(start ? "Started. It is on the Now tab." : "Added for later today.")
}
const me = useMe()
const editing = ref(false)
const draft = reactive({ personIds: [] as string[], text: '', direction: 'i_owe' as Commitment['direction'], dueDate: '', source: '' })
const errors = ref<Record<string, string>>({})
const textInput = ref<HTMLInputElement>()
const creatingPerson = ref(false)
const row = ref<HTMLLIElement>()
keepRowFocus(row)

const closed = computed(() => props.c.status !== 'open')
const overdue = computed(() => props.c.status === 'open' && isOverdue(props.c.dueDate, me.today))
const pending = computed(() => isTemp(props.c.id))

function toggle(e: Event) {
  const checked = (e.target as HTMLInputElement).checked
  actions.setCommitmentStatus(props.c, checked ? 'done' : 'open').catch(() => {})
}

function setStatus(status: Commitment['status']) {
  actions.setCommitmentStatus(props.c, status).catch(() => {})
}

function close() {
  editing.value = false
  nextTick(() => row.value?.focus())
}

function remove() {
  actions.deleteCommitment(props.c.id).catch(() => {})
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
  close()
  try {
    await actions.updateCommitment(props.c.id, r.data)
  } catch { /* reverted */ }
}

const ready = (fn: () => void) => () => { if (!pending.value) fn() }
const onKey = rowKeys({
  'Space': ready(() => { if (props.c.status !== 'dropped') setStatus(props.c.status === 'open' ? 'done' : 'open') }),
  'd': ready(() => setStatus(props.c.status === 'open' ? 'dropped' : 'open')),
  'Enter': () => navigateTo(`/people/${props.c.personId}`),
  'e': props.menu ? ready(edit) : undefined,
  'x': props.menu ? ready(remove) : undefined,
})
</script>

<template>
  <li
    :id="`item-${c.id}`" ref="row" class="rounded-control -mx-2 px-2 py-1.5"
    v-bind="editing ? {} : { 'data-row': '', 'tabindex': -1 }" @keydown="!editing && onKey($event)"
  >
    <form v-if="editing" class="flex flex-col gap-2" novalidate @submit.prevent="save" @keydown.esc.prevent="close">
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
        <button type="button" class="btn btn-secondary" @click="close">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="creatingPerson">Save</button>
      </div>
    </form>
    <div v-else class="flex items-start gap-3">
      <label class="shrink-0 w-[var(--h-control)] h-[var(--h-control)] -my-2 -ml-2 grid place-items-center cursor-pointer">
        <input
          type="checkbox" class="w-[18px] h-[18px] accent-[var(--ink)] cursor-pointer" :checked="c.status === 'done'"
          :disabled="pending || c.status === 'dropped'" title="Done (Space)" @change="toggle"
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
        <DropdownMenuTrigger class="row-actions btn btn-quiet btn-icon shrink-0 -my-1.5" :disabled="pending" :aria-label="`Actions for ${c.text}`">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="3.5" cy="8" r="1.3" fill="currentColor" /><circle cx="8" cy="8" r="1.3" fill="currentColor" /><circle cx="12.5" cy="8" r="1.3" fill="currentColor" /></svg>
        </DropdownMenuTrigger>
        <DropdownMenuPortal>
          <DropdownMenuContent class="menu" align="end" :side-offset="4">
            <template v-if="c.direction === 'i_owe' && c.status === 'open'">
              <DropdownMenuItem class="menu-item" @select="toTask(true)">Start</DropdownMenuItem>
              <DropdownMenuItem class="menu-item" @select="toTask(false)">Add for later today</DropdownMenuItem>
            </template>
            <DropdownMenuItem class="menu-item" @select="edit">Edit <kbd class="kbd ml-auto">E</kbd></DropdownMenuItem>
            <DropdownMenuItem v-if="c.status === 'open'" class="menu-item" @select="setStatus('dropped')">Mark as dropped <kbd class="kbd ml-auto">D</kbd></DropdownMenuItem>
            <DropdownMenuItem v-else class="menu-item" @select="setStatus('open')">Reopen <kbd class="kbd ml-auto">D</kbd></DropdownMenuItem>
            <DropdownMenuItem class="menu-item" @select="remove">Delete <kbd class="kbd ml-auto">X</kbd></DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenuPortal>
      </DropdownMenuRoot>
    </div>
  </li>
</template>
