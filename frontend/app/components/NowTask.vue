<script setup lang="ts">
// The running task: one solid block, with its bead on the same line as the
// day's others.
import { DropdownMenuItem } from 'reka-ui'
import type { Entry, Goal } from '~/types'
import { formatDuration, formatSpent, formatTimer } from '~/utils/time'

const props = defineProps<{ task: Entry }>()
const emit = defineEmits<{ edit: [] }>()
const { activeSeconds } = useNow()
const actions = useActions()
const goals = useData().list<Goal>('goals')

const people = usePeopleNames(() => props.task.personIds)
const goal = computed(() => goals.items.find(g => g.id === props.task.goalId)?.title)
const total = computed(() => props.task.totalSeconds + activeSeconds.value - props.task.todaySeconds)
const estimate = computed(() => (props.task.estimateMin ?? 0) * 60)
/** The total when earlier days count towards it, and the estimate if there is one. */
const beside = computed(() => {
  const before = props.task.totalSeconds > props.task.todaySeconds
  if (estimate.value) return `${before ? `${formatDuration(total.value)} ` : ''}of ${formatDuration(estimate.value)}`
  return before ? `${formatDuration(total.value)} in total` : ''
})

const row = ref<HTMLElement>()
keepRowFocus(row)
const go = (to: Entry['status']) => actions.transitionEntry(props.task.id, to).catch(() => {})
const onKey = rowKeys({
  Space: () => go('open'),
  Enter: () => go('done'),
  p: () => go('parked'),
  e: () => emit('edit'),
  x: () => actions.deleteEntry(props.task.id).catch(() => {}),
})
</script>

<template>
  <section :id="`item-${task.id}`" ref="row" data-row tabindex="-1" class="chrome slab" aria-label="Running task" @keydown="onKey">
    <div class="flex items-start gap-5">
      <div class="min-w-0 flex-1">
        <h2 class="slab-title font-display font-semibold line-clamp-4" :title="task.text.length > 160 ? task.text : undefined">{{ task.text }}</h2>
        <p v-if="goal || people" class="meta mt-0.5">{{ [goal, people].filter(Boolean).join(' · ') }}</p>
      </div>
      <div class="shrink-0 text-right">
        <p class="spent font-display font-semibold" role="timer" aria-live="off" :title="formatTimer(activeSeconds)">{{ formatSpent(activeSeconds) }}</p>
        <p v-if="beside" class="mt-1" :class="estimate && total > estimate ? 'overdue text-meta' : 'meta'">{{ beside }}</p>
      </div>
    </div>
    <TaskNotes :task="task" class="mt-3" />
    <div class="flex flex-wrap items-center gap-1.5 sm:gap-2 mt-3.5">
      <button type="button" class="btn btn-primary" @click="go('open')">Pause</button>
      <button type="button" class="btn btn-secondary" @click="go('done')">Finish</button>
      <ParkMenu :task="task"><button type="button" class="btn btn-secondary">Park</button></ParkMenu>
      <TaskMenu :task="task" trigger-class="btn btn-quiet btn-icon">
        <DropdownMenuItem class="menu-item" @select="emit('edit')">Edit</DropdownMenuItem>
        <DropdownMenuItem class="menu-item sm:hidden" @select="openFocus">Focus</DropdownMenuItem>
      </TaskMenu>
      <button type="button" class="btn btn-quiet ml-auto hidden sm:inline-flex" @click="openFocus">Focus <kbd class="kbd">g f</kbd></button>
    </div>
  </section>
</template>

<style scoped>
.slab-title { font-size: 20px; line-height: 26px; letter-spacing: -0.01em; overflow-wrap: anywhere; text-wrap: pretty; }
.spent { font-size: 34px; line-height: 30px; letter-spacing: -0.025em; white-space: nowrap; }
@media (max-width: 639px) { .spent { font-size: 28px; } }
</style>
