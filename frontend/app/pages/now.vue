<script setup lang="ts">
import type { Entry } from '~/types'
import { formatSpent } from '~/utils/time'

definePageMeta({ flush: true }) // the parked tray sits on the bottom edge
useHead({ title: 'Now' })
const data = useData()
const me = useMe()
const actions = useActions()
const { state, active, done } = useNow()
const parkedList = data.list<Entry>('entries', { status: 'parked' })
useHighlight(() => state.status === 'ready' && parkedList.status === 'ready')

// the order being saved, shown until the server has it
const order = ref<string[] | null>(null)
const queue = computed(() => {
  const q = state.data?.queue ?? []
  const o = order.value
  return o ? [...q].sort((a, b) => o.indexOf(a.id) - o.indexOf(b.id)) : q
})
// Everything unfinished that is not for today: left over from earlier days
// first, then parked, soonest back first.
const tray = computed(() => [
  ...(state.data?.leftover ?? []),
  ...parkedList.items.filter(t => !t.parkUntil || t.parkUntil > me.today)
    .sort((a, b) => (a.parkUntil ?? '9').localeCompare(b.parkUntil ?? '9')),
])

// A long list of finished tasks folds, so the running one stays in view.
const KEEP = 3
const unfolded = ref(false)
const folded = computed(() => (unfolded.value || done.value.length <= KEEP + 1 ? [] : done.value.slice(0, -KEEP)))
const shown = computed(() => done.value.slice(folded.value.length))
const foldedSeconds = computed(() => folded.value.reduce((n, t) => n + t.todaySeconds, 0))

// One task is open at a time. A started one moves to the block.
const openId = ref<string | null>(null)
const toggle = (t: Entry) => { openId.value = openId.value === t.id ? null : t.id }
watch(() => active.value?.id, (id) => { if (id === openId.value) openId.value = null })

// add
const asked = ref('')
const title = ref('')
function ask() {
  const t = asked.value.trim()
  if (!t) return
  asked.value = ''
  actions.createEntry({ text: t, status: 'active' }).catch(() => {})
}
function add(start: boolean) {
  const t = title.value.trim()
  if (!t) return
  title.value = ''
  actions.createEntry({ text: t, status: start ? 'active' : 'open' }).catch(() => {})
}

// reorder
let moves = 0
async function place(ids: string[], first?: () => Promise<unknown>) {
  order.value = ids
  const mine = ++moves
  try {
    await first?.()
    await actions.reorderEntries(ids)
  } catch { /* a toast says why */ }
  if (mine === moves) order.value = null
}
function move(i: number, delta: number) {
  const ids = queue.value.map(t => t.id)
  const [id] = ids.splice(i, 1)
  ids.splice(i + delta, 0, id!)
  place(ids)
}

// drag: within today, from the tray into today, from today into the tray
const dragged = ref<Entry | null>(null)
const fromTray = computed(() => tray.value.some(t => t.id === dragged.value?.id))
/** Dropped on today's task number `i`, or elsewhere on the day. */
function dropToday(i?: number) {
  const t = dragged.value
  dragged.value = null
  if (!t) return
  const from = queue.value.findIndex(q => q.id === t.id)
  if (from >= 0) {
    if (i !== undefined && i !== from) move(from, i - from)
  } else if (i === undefined) {
    actions.moveToToday(t).catch(() => {})
  } else {
    const ids = queue.value.map(q => q.id)
    ids.splice(i, 0, t.id)
    place(ids, () => actions.moveToToday(t))
  }
}
function dropTray() {
  const t = fromTray.value ? null : dragged.value
  dragged.value = null
  if (t) actions.transitionEntry(t.id, 'parked').catch(() => {})
}

/** A mouse wheel moves a full tray sideways. */
function wheel(e: WheelEvent) {
  const el = e.currentTarget as HTMLElement
  if (el.scrollWidth <= el.clientWidth || e.deltaX) return
  e.preventDefault()
  el.scrollLeft += e.deltaY
}

const editOpen = ref(false)
const editId = ref<string | null>(null)
function edit(t: Entry) {
  editId.value = t.id
  editOpen.value = true
}
</script>

<template>
  <div class="flex-1 flex flex-col">
    <h1 class="sr-only">Now</h1>
    <NowAlerts class="mb-4 w-full max-w-[800px] mx-auto" />
    <LoadState :state="state" :rows="4">
      <div class="now-grid">
        <NowClock class="now-clock" />

        <div class="now-day" @dragover.prevent @drop.prevent="dropToday()">
          <ol v-if="done.length" class="line is-past" aria-label="Done today">
            <li v-if="folded.length" class="fold">
              <button type="button" class="meta" @click="unfolded = true">{{ folded.length }} more done{{ foldedSeconds ? `, ${formatSpent(foldedSeconds)}` : '' }}</button>
            </li>
            <TaskRow v-for="t in shown" :key="t.id" :task="t" kind="done" :open="openId === t.id" @toggle="toggle(t)" @edit="edit(t)" />
          </ol>

          <div class="in-hand">
            <NowTask v-if="active" :key="active.id" :task="active" @edit="edit(active)" />
            <form v-else class="chrome slab is-idle flex items-center gap-3" @submit.prevent="ask">
              <input v-model="asked" class="ask font-display font-semibold" aria-label="What are you working on?" placeholder="What are you working on?" maxlength="1000" autocomplete="off">
              <button type="submit" class="btn btn-primary" :disabled="!asked.trim()">Start</button>
            </form>
          </div>

          <ol class="line is-ahead" aria-label="Today">
            <TaskRow
              v-for="(t, i) in queue" :key="t.id" :task="t" kind="queue" :open="openId === t.id" :first="i === 0" :last="i === queue.length - 1"
              :class="dragged?.id === t.id && 'opacity-40'" @toggle="toggle(t)" @edit="edit(t)" @move="move(i, $event)"
              @dragstart="dragged = t" @dragend="dragged = null" @dragover.prevent @drop.prevent.stop="dropToday(i)"
            />
            <li class="add">
              <TaskIcon name="plus" :size="10" class="add-plus" />
              <form class="flex items-center gap-1.5 min-w-0" @submit.prevent="add(false)">
                <input
                  id="task-title" v-model="title" aria-label="Add for later today" placeholder="Add for later today" maxlength="1000" autocomplete="off"
                  data-shortcut="new" @keydown.enter.shift.prevent="add(true)"
                >
                <template v-if="title.trim()">
                  <button type="submit" class="btn btn-secondary">Add</button>
                  <button type="button" class="btn btn-quiet" @click="add(true)">Start now</button>
                </template>
              </form>
            </li>
          </ol>
        </div>
      </div>

      <section v-if="tray.length || dragged" class="tray" aria-label="Parked" @dragover.prevent @drop.prevent="dropTray">
        <ul @wheel="wheel">
          <TaskRow
            v-for="t in tray" :key="t.id" :task="t" kind="parked" :open="openId === t.id"
            :class="dragged?.id === t.id && 'opacity-40'" @toggle="toggle(t)" @edit="edit(t)" @dragstart="dragged = t" @dragend="dragged = null"
          />
          <li v-if="dragged && !fromTray" class="tray-here">Park here</li>
        </ul>
      </section>
    </LoadState>
    <EntryDialog v-if="editId" :key="editId" v-model:open="editOpen" :entry-id="editId" />
  </div>
</template>

<style scoped>
/* The day and the clock beside it, centered as a pair; on narrow screens the clock
   is above. The running task is anchored: finished tasks stack up from it and the
   queue runs down, so it stays put as either grows, until the finished ones fill
   the space above. The clock lines up with it. */
.now-grid { flex: 1; display: grid; grid-template-columns: minmax(0, 1fr); gap: 24px; align-content: start; padding: 8px 0 32px; }
@media (min-width: 1000px) {
  .now-grid { grid-template-columns: minmax(0, 620px) 212px; column-gap: 56px; row-gap: 0; justify-content: center; grid-template-rows: minmax(var(--now-above), max-content) auto 1fr; }
  .now-day { grid-area: 1 / 1 / 4; display: grid; grid-template-rows: subgrid; }
  .now-day > .is-past { grid-row: 1; align-self: end; }
  .now-day > .in-hand { grid-row: 2; }
  .now-day > .is-ahead { grid-row: 3; align-self: start; }
  .now-clock { grid-area: 2 / 2 / 4; align-self: start; position: sticky; top: 24px; }
}

.in-hand { padding-bottom: 14px; }
.is-past { padding-bottom: 14px; }
.line { position: relative; }
.line::before { content: ''; position: absolute; left: 13px; top: 0; bottom: 0; width: 2px; background: var(--wash); }
.is-past::before { top: 20px; }
.is-ahead::before { bottom: 24px; }
.fold { padding-left: 34px; }
.fold > button { min-height: 36px; text-decoration: underline; text-underline-offset: 3px; }

.ask { flex: 1; min-width: 0; height: 40px; background: none; border: 0; outline: 0; font-size: 20px; letter-spacing: -0.01em; }
.ask::placeholder, .add input::placeholder { color: var(--muted); opacity: 1; }
.slab.is-idle:focus-within { outline: 2px solid var(--accent); outline-offset: 2px; }
.add { position: relative; display: grid; grid-template-columns: 12px minmax(0, 1fr); column-gap: 14px; align-items: center; min-height: 44px; padding: 4px 6px 4px 8px; border-radius: var(--r-field); }
.add:focus-within { background: var(--hover); box-shadow: inset 2px 0 0 var(--accent); }
.add-plus { box-sizing: content-box; margin-left: -3px; padding: 4px; background: var(--bg); color: var(--muted); }
.add input { flex: 1; min-width: 0; height: 36px; background: none; border: 0; outline: 0; }

/* on the bottom edge of the page, in reach while the day scrolls */
.tray { position: sticky; bottom: 0; z-index: 2; margin-inline: -12px; overflow: clip; background: var(--bg); }
/* the cards hang down into the padding, which the tray cuts off */
.tray > ul { display: flex; justify-content: safe center; align-items: flex-end; gap: 8px; padding: 0 12px var(--tab-hidden); margin-bottom: calc(-1 * var(--tab-hidden)); overflow-x: auto; scrollbar-width: none; --tab-hidden: 22px; }
.tray-here { flex: 0 0 200px; padding: 12px 14px 20px; border: 2px dashed var(--muted); border-bottom: 0; border-radius: 12px 12px 0 0; text-align: center; font-weight: 500; }
@media (max-width: 639px) { .ask { font-size: 17px; } }
</style>
