<script setup lang="ts">
import type { Entry, Person } from '~/types'
import { isTemp } from '~/composables/useActions'
import { formatSpent } from '~/utils/time'

const props = defineProps<{ entry: Entry; people: Map<string, Person>; compact?: boolean }>()
const emit = defineEmits<{ edit: [] }>()
const actions = useActions()
const savingWin = ref(false)
const row = ref<HTMLLIElement>()
keepRowFocus(row)

const saved = computed(() => !!props.entry.winId)
const pending = computed(() => isTemp(props.entry.id))

const edit = () => emit('edit')
const reopen = () => { actions.reopenEntry(props.entry).catch(() => {}) }
const remove = () => { actions.deleteEntry(props.entry.id).catch(() => {}) }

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
const onKey = rowKeys({ e: ready(edit), Enter: ready(edit), r: ready(reopen), x: ready(remove), w: saveWin })
</script>

<template>
  <li
    :id="`item-${entry.id}`" ref="row" class="rounded-control -mx-2 px-2 py-0.5"
    v-bind="compact ? {} : { 'data-row': '', 'tabindex': -1 }" @keydown="!compact && onKey($event)"
  >
    <div class="flex flex-col sm:flex-row sm:items-start gap-1 sm:gap-3">
      <div class="flex-1 min-w-0 flex flex-wrap items-baseline gap-x-2 gap-y-1 py-1.5">
        <p class="break-words min-w-0">{{ entry.text }}</p>
        <NuxtLink v-for="pid in entry.personIds" :key="pid" :to="`/people/${pid}`" class="chip text-ink">{{ people.get(pid)?.name ?? '...' }}</NuxtLink>
        <span v-for="t in entry.tags" :key="t" class="chip">#{{ t }}</span>
        <span v-if="entry.totalSeconds" class="meta">{{ formatSpent(entry.totalSeconds) }}</span>
        <p v-if="entry.notes && !compact" class="meta basis-full whitespace-pre-line break-words line-clamp-3">{{ entry.notes }}</p>
      </div>
      <div v-if="!compact" class="row-actions flex items-center shrink-0 -ml-2 sm:ml-0">
        <button class="btn btn-quiet" :disabled="saved || pending || savingWin" title="Save as win (W)" @click="saveWin">
          {{ saved ? 'Saved as win' : 'Save as win' }}
        </button>
        <button class="btn btn-quiet btn-icon" :disabled="pending" aria-label="Reopen entry" title="Reopen (R)" @click="reopen"><TaskIcon name="up" /></button>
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
