<script setup lang="ts">
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import type { Checkin, Goal } from '~/types'
import { isTemp } from '~/composables/useActions'
import { formatDay, monthKey, monthLabel, prevMonthKey } from '~/utils/dates'

const props = defineProps<{ goal: Goal; first?: boolean; last?: boolean }>()
const emit = defineEmits<{ move: [delta: number]; arm: [] }>()
const me = useMe()
const actions = useActions()
const month = computed(() => monthKey(me.today))
const active = computed(() => props.goal.status === 'active')
const checkedIn = computed(() => props.goal.checkins.some(c => c.month === month.value))
const stale = computed(() => active.value && !checkedIn.value && !props.goal.checkins.some(c => c.month === prevMonthKey(me.today)))
const pending = computed(() => isTemp(props.goal.id))
const editOpen = ref(false)
const deleteOpen = ref(false)
const editing = ref<string | null>(null)
const editText = ref('')

function startEdit(c: Checkin) {
  editing.value = c.id
  editText.value = c.text
}
async function saveEdit(c: Checkin) {
  const t = editText.value.trim()
  editing.value = null
  if (t && t !== c.text) await actions.updateCheckin(props.goal, c, t).catch(() => {})
}
const setStatus = (status: Goal['status']) => actions.updateGoal(props.goal.id, { status }).catch(() => {})

const card = ref<HTMLElement>()
keepRowFocus(card)
function move(delta: number) {
  if ((delta < 0 && props.first) || (delta > 0 && props.last)) return
  emit('move', delta)
  requestAnimationFrame(() => card.value?.focus()) // the card moved in the DOM, which drops focus
}
const ready = (fn: () => void) => () => { if (!pending.value) fn() }
const onKey = rowKeys({
  'e': ready(() => { editOpen.value = true }),
  'x': ready(() => { deleteOpen.value = true }),
  'Enter': () => card.value?.querySelector<HTMLInputElement>('form input')?.focus(),
  'Shift+ArrowUp': ready(() => active.value && move(-1)),
  'Shift+ArrowDown': ready(() => active.value && move(1)),
})
</script>

<template>
  <article :id="`item-${goal.id}`" ref="card" class="card p-3" data-row tabindex="-1" @keydown="onKey">
    <div class="flex items-start gap-3">
      <span
        v-if="active" class="hidden sm:grid place-items-center w-5 h-8 -ml-2 text-muted cursor-grab shrink-0" aria-hidden="true"
        title="Drag to reorder" @pointerdown="emit('arm')"
      >
        <svg width="10" height="16" viewBox="0 0 10 16"><g fill="currentColor"><circle cx="3" cy="3" r="1.2" /><circle cx="7" cy="3" r="1.2" /><circle cx="3" cy="8" r="1.2" /><circle cx="7" cy="8" r="1.2" /><circle cx="3" cy="13" r="1.2" /><circle cx="7" cy="13" r="1.2" /></g></svg>
      </span>
      <div class="flex-1 min-w-0">
        <h2 class="text-section font-semibold break-words">{{ goal.title }}</h2>
        <p v-if="goal.description" class="text-muted mt-0.5 break-words">{{ goal.description }}</p>
        <div class="flex flex-wrap items-center gap-2 mt-2">
          <NuxtLink :to="`/wins?goal=${goal.id}`" class="chip text-ink">{{ goal.winCount }} wins</NuxtLink>
          <template v-if="active">
            <span v-if="checkedIn" class="chip">Checked in this month</span>
            <span v-else class="chip chip-accent">No check-in this month</span>
          </template>
          <span v-else class="chip">{{ goal.status === 'achieved' ? 'Achieved' : 'Abandoned' }}</span>
          <span v-if="goal.targetDate" class="meta">Target {{ formatDay(goal.targetDate, me.today) }}</span>
        </div>
      </div>
      <div class="flex items-center shrink-0 -mr-2 -mt-1">
        <template v-if="active">
          <button class="btn btn-quiet btn-icon" :disabled="first || pending" :aria-label="`Move ${goal.title} up`" title="Move up (Shift+Up)" @click="emit('move', -1)">
            <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true"><path d="M3 9l4-4 4 4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
          </button>
          <button class="btn btn-quiet btn-icon" :disabled="last || pending" :aria-label="`Move ${goal.title} down`" title="Move down (Shift+Down)" @click="emit('move', 1)">
            <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true"><path d="M3 5l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
          </button>
        </template>
        <DropdownMenuRoot>
          <DropdownMenuTrigger class="btn btn-quiet btn-icon" :disabled="pending" :aria-label="`Actions for ${goal.title}`">
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="3.5" cy="8" r="1.3" fill="currentColor" /><circle cx="8" cy="8" r="1.3" fill="currentColor" /><circle cx="12.5" cy="8" r="1.3" fill="currentColor" /></svg>
          </DropdownMenuTrigger>
          <DropdownMenuPortal>
            <DropdownMenuContent class="menu" align="end" :side-offset="4">
              <DropdownMenuItem class="menu-item" @select="editOpen = true">Edit <kbd class="kbd ml-auto">E</kbd></DropdownMenuItem>
              <template v-if="active">
                <DropdownMenuItem class="menu-item" @select="setStatus('achieved')">Mark achieved</DropdownMenuItem>
                <DropdownMenuItem class="menu-item" @select="setStatus('abandoned')">Abandon</DropdownMenuItem>
              </template>
              <DropdownMenuItem v-else class="menu-item" @select="setStatus('active')">Make active again</DropdownMenuItem>
              <DropdownMenuItem class="menu-item" @select="deleteOpen = true">Delete <kbd class="kbd ml-auto">X</kbd></DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenuPortal>
        </DropdownMenuRoot>
      </div>
    </div>

    <p v-if="stale" role="note" class="mt-2 border-l-2 border-accent pl-3 font-medium">
      No progress logged for 2 months. Keep, change, or drop it?
    </p>

    <CheckinForm v-if="active && !pending" class="mt-3" :goal="goal" :month="month" />

    <ol v-if="goal.checkins.length" class="mt-3 border-t border-line">
      <li v-for="c in goal.checkins" :id="`item-${c.id}`" :key="c.id" class="flex items-start gap-3 py-2 border-b border-line last:border-0 rounded-control">
        <span class="meta w-[72px] shrink-0 pt-0.5">{{ monthLabel(c.month) }}</span>
        <form v-if="editing === c.id" class="flex-1 flex gap-2" @submit.prevent="saveEdit(c)" @keydown.esc.prevent="editing = null">
          <input v-model="editText" class="field" maxlength="1000" aria-label="Check-in text" autofocus>
          <button class="btn btn-secondary">Save</button>
        </form>
        <p v-else class="flex-1 min-w-0 break-words">{{ c.text }}</p>
        <div v-if="editing !== c.id && !isTemp(c.id)" class="flex shrink-0 -my-2 -mr-2">
          <button class="btn btn-quiet btn-icon" :aria-label="`Edit check-in for ${monthLabel(c.month)}`" @click="startEdit(c)">
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M10.5 2.5l3 3L6 13H3v-3z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
          </button>
          <button class="btn btn-quiet btn-icon" :aria-label="`Delete check-in for ${monthLabel(c.month)}`" @click="actions.deleteCheckin(goal, c).catch(() => {})">
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
          </button>
        </div>
      </li>
    </ol>
    <GoalDialog v-model:open="editOpen" :goal="goal" />
    <ConfirmDialog
      v-model:open="deleteOpen" :title="`Delete ${goal.title}?`"
      description="This deletes its check-ins. Linked wins stay, unlinked." confirm-label="Delete goal"
      @confirm="actions.deleteGoal(goal.id).catch(() => {})"
    />
  </article>
</template>
