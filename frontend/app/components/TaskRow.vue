<script setup lang="ts">
// An entry in the day's line, or a card in the parked tray. Its button opens it
// in place.
import type { Entry } from '~/types'
import { daysBetween, shortDay } from '~/utils/dates'
import { clockTime, formatDuration, formatSpent } from '~/utils/time'

const props = defineProps<{
  task: Entry
  kind: 'queue' | 'parked' | 'done'
  open?: boolean
  first?: boolean
  last?: boolean
}>()
const emit = defineEmits<{ toggle: []; edit: []; move: [delta: number] }>()
const actions = useActions()
const me = useMe()
const people = usePeopleNames(() => props.task.personIds)

const row = ref<HTMLElement>()
keepRowFocus(row)
watch(() => props.open, o => o && nextTick(() => row.value?.scrollIntoView({ block: 'nearest', inline: 'nearest' })))
const go = (to: Entry['status']) => actions.transitionEntry(props.task.id, to).catch(() => {})
function move(delta: number) {
  if ((delta < 0 && props.first) || (delta > 0 && props.last)) return
  emit('move', delta)
  requestAnimationFrame(() => row.value?.focus())
}
const onKey = rowKeys({
  'Space': () => (props.kind === 'done' ? undefined : go('active')),
  'Enter': () => (props.kind === 'done' ? undefined : go('done')),
  'p': () => (props.kind === 'queue' ? go('parked') : undefined),
  'e': () => emit('edit'),
  'x': () => actions.deleteEntry(props.task.id).catch(() => {}),
  'Shift+ArrowUp': () => props.kind === 'queue' && move(-1),
  'Shift+ArrowDown': () => props.kind === 'queue' && move(1),
})

// A bead is as tall as the time it stands for; with no estimate it is round.
const bead = computed(() => {
  const t = props.task
  const min = props.kind === 'done' ? t.todaySeconds / 60 : t.estimateMin ? Math.max(5, t.estimateMin - t.totalSeconds / 60) : 0
  return `${Math.round(Math.min(56, Math.max(12, min * 0.6)))}px`
})
const time = computed(() => {
  const t = props.task
  if (t.status === 'parked') return 'Back from parked'
  if (t.estimateMin) return `${t.totalSeconds ? `${formatSpent(t.totalSeconds)} of ` : ''}${formatDuration(t.estimateMin * 60)}`
  return t.totalSeconds ? formatSpent(t.totalSeconds) : ''
})
/** Why a task is in the tray. Orange when left over, or parked for over a month. */
const why = computed(() => {
  const t = props.task
  if (t.status === 'open') return { text: `From ${shortDay(t.date, me.today)}`, late: true }
  if (t.parkUntil) return { text: `Back ${shortDay(t.parkUntil, me.today)}`, late: false }
  const days = daysBetween(t.updatedAt.slice(0, 10), me.today)
  return { text: days < 1 ? 'Parked today' : `Parked ${days} ${days === 1 ? 'day' : 'days'}`, late: days > 30 }
})
</script>

<template>
  <li
    :id="`item-${task.id}`" ref="row" data-row tabindex="-1" :class="[kind === 'parked' ? 'tab' : 'it', `is-${kind}`, open && 'is-open']"
    :draggable="kind !== 'done' && !open" @keydown="onKey"
  >
    <button v-if="kind === 'parked'" type="button" class="tab-hit" :aria-expanded="!!open" @click="emit('toggle')">
      <span class="text-meta" :class="why.late ? 'overdue' : 'text-muted'">{{ why.text }}<span v-if="people" class="text-muted"> · {{ people }}</span></span>
      <span class="font-medium">{{ task.text }}</span>
    </button>
    <template v-else>
      <span class="bead" :style="{ height: bead }" />
      <button type="button" class="it-hit" :aria-expanded="!!open" @click="emit('toggle')">
        <span class="it-title" :class="[kind === 'done' ? 'text-muted' : 'font-medium', !open && 'line-clamp-3']"><span class="mr-2">{{ task.text }}</span><span v-if="people" class="meta font-normal inline-block max-w-full">{{ people }}</span></span>
        <template v-if="kind === 'done'">
          <span class="meta">{{ task.completedAt ? clockTime(task.completedAt, me.timeZone) : '' }}</span>
          <span class="meta min-w-[46px] text-right whitespace-nowrap">{{ task.todaySeconds ? formatSpent(task.todaySeconds) : '' }}</span>
        </template>
        <span v-else class="it-time meta whitespace-nowrap">{{ time }}</span>
      </button>
      <button v-if="kind === 'queue' && !open" type="button" class="it-start btn btn-secondary" :aria-label="`Start ${task.text}`" @click="go('active')">Start</button>
    </template>
    <TaskOpen v-if="open" :task="task" :kind="kind" class="col-start-2 min-w-0" @edit="emit('edit')" />
  </li>
</template>

<style scoped>
/* in the day's line */
.it { position: relative; display: grid; grid-template-columns: 12px minmax(0, 1fr); column-gap: 14px; align-items: center; min-height: 44px; padding: 4px 12px 4px 8px; border-radius: var(--r-field); transition: background-color var(--t-fast); }
.bead { z-index: 1; width: 12px; border-radius: 6px; background: var(--bead); }
.is-queue > .bead { background: var(--bg); border: 2px solid var(--muted); }
.it.is-open { background: var(--hover); }
.it.is-open > .bead { align-self: start; margin-top: 12px; background: var(--bead); border-color: var(--bead); }
.it-hit { display: flex; align-items: center; gap: 12px; min-width: 0; min-height: 36px; text-align: left; border-radius: 4px; }
.it-title { flex: 1; min-width: 0; overflow-wrap: anywhere; }
/* over the time, so nothing moves when it shows */
.it-start { position: absolute; right: 6px; top: calc(50% - var(--h-control) / 2); opacity: 0; pointer-events: none; }
.it-start:focus-visible { opacity: 1; pointer-events: auto; }

/* in the tray: half hidden behind the frame, up when reached for */
.tab { flex: 0 1 240px; min-width: 150px; padding: 0 14px; background: var(--card); border-radius: 12px 12px 0 0; transform: translateY(var(--tab-hidden)); transition: transform 160ms var(--ease-out); cursor: grab; }
.tab:focus, .tab:focus-within { transform: translateY(4px); }
.tab.is-open { flex: 0 0 280px; transform: none; cursor: auto; }
.tab[data-row]:focus-visible { background: var(--card); box-shadow: inset 0 2px 0 var(--accent); }
.tab-hit { display: block; width: 100%; padding: 8px 0 26px; text-align: left; outline-offset: -2px; }
.tab-hit > span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tab.is-open > .tab-hit { padding-bottom: 4px; }
.tab.is-open > .tab-hit > span { white-space: normal; overflow-wrap: anywhere; }

@media (hover: hover) and (pointer: fine) {
  .it:hover { background: var(--hover); }
  .it:hover > .it-start { opacity: 1; pointer-events: auto; }
  .is-queue:not(.is-open):hover .it-time { visibility: hidden; }
  .tab:not(.is-open):hover { transform: translateY(4px); }
}
@media (max-width: 639px) { .tab:not(.is-open) { flex: 0 0 168px; } }
@media (prefers-reduced-motion: reduce) { .tab { transition: none; } }
</style>
