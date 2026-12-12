<script setup lang="ts">
import type { Task } from '~/types'
import { daysBetween, formatDay } from '~/utils/dates'
import { formatDuration, formatTimer } from '~/utils/time'

const props = defineProps<{
  task: Task
  kind: 'active' | 'queue' | 'leftover' | 'done' | 'parked'
  selected?: boolean
  seconds?: number // the running timer, for the active row
  first?: boolean
  last?: boolean
}>()
const emit = defineEmits<{ select: []; edit: []; move: [delta: number] }>()
const actions = useActions()
const me = useMe()

const row = ref<HTMLElement>()
keepRowFocus(row)
const go = (to: Task['status'], extra = {}) => actions.transitionTask(props.task.id, to, extra).catch(() => {})
const toToday = () => actions.updateTask(props.task.id, { plannedFor: me.today }).catch(() => {})
function move(delta: number) {
  if ((delta < 0 && props.first) || (delta > 0 && props.last)) return
  emit('move', delta)
  requestAnimationFrame(() => row.value?.focus())
}
const startable = computed(() => props.kind === 'queue' || props.kind === 'leftover' || props.kind === 'parked')
const onKey = rowKeys({
  'Space': () => (props.kind === 'active' ? go('open') : startable.value ? go('active') : undefined),
  'Enter': () => (props.kind === 'done' ? undefined : go('done')),
  'p': () => (props.kind === 'parked' || props.kind === 'done' ? undefined : go('parked')),
  'e': () => emit('edit'),
  'x': () => actions.deleteTask(props.task.id).catch(() => {}),
  'Shift+ArrowUp': () => props.kind === 'queue' && move(-1),
  'Shift+ArrowDown': () => props.kind === 'queue' && move(1),
})
const parkedDays = computed(() => daysBetween(props.task.updatedAt.slice(0, 10), me.today))
</script>

<template>
  <li
    :id="`item-${task.id}`" ref="row" data-row tabindex="-1"
    class="task-row flex flex-wrap items-center gap-x-2 px-3 min-h-[40px] py-1.5 rounded-[var(--r-field)] cursor-pointer select-none"
    :class="[kind === 'active' && 'card task-running', selected && kind !== 'active' && 'is-selected']"
    :aria-current="selected ? 'true' : undefined"
    @click="emit('select')" @keydown="onKey"
  >
    <span v-if="kind === 'active'" class="w-2 h-2 rounded-full bg-accent shrink-0" aria-hidden="true" />
    <span class="flex-1 min-w-[140px] truncate" :class="kind === 'active' && 'font-medium'">{{ task.title }}</span>
    <span v-if="kind === 'active'" class="meta tabular-nums">{{ formatTimer(seconds ?? 0) }}<span class="sr-only"> running</span></span>
    <template v-else-if="kind === 'queue'">
      <span v-if="task.status === 'parked'" class="chip">Back from parked</span>
      <span v-if="task.todaySeconds" class="meta">{{ formatDuration(task.todaySeconds) }}</span>
    </template>
    <template v-else-if="kind === 'leftover'">
      <span class="meta">{{ formatDay(task.plannedFor, me.today).split(',')[0] }}</span>
      <span class="flex -mr-2" @click.stop>
        <button type="button" class="btn btn-quiet" @click="toToday">Today</button>
        <button type="button" class="btn btn-quiet" @click="go('parked')">Park</button>
        <button type="button" class="btn btn-quiet" @click="go('dropped')">Drop</button>
      </span>
    </template>
    <span v-else-if="kind === 'done'" class="meta">{{ formatDuration(task.totalSeconds) }}</span>
    <template v-else-if="kind === 'parked'">
      <span :class="parkedDays > 30 ? 'overdue text-meta' : 'meta'">
        {{ task.parkUntil ? `Back ${formatDay(task.parkUntil, me.today)}` : `Parked ${parkedDays} ${parkedDays === 1 ? 'day' : 'days'}` }}
      </span>
    </template>
  </li>
</template>

<style scoped>
.task-row { transition: background-color var(--t-fast); }
.is-selected { background: var(--card); box-shadow: 0 0 0 1px var(--line); }
.task-running { --edge: var(--accent); --rim: 2px; }
@media (hover: hover) and (pointer: fine) {
  .task-row:not(.card):not(.is-selected):hover { background: var(--hover); }
}
</style>
