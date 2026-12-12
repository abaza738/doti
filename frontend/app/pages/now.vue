<script setup lang="ts">
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuSeparator, DropdownMenuTrigger } from 'reka-ui'
import type { Goal, Task } from '~/types'
import { addDays, weekStartOf } from '~/utils/dates'
import { clockTime, formatDuration, formatTimer } from '~/utils/time'

useHead({ title: 'Now' })
const data = useData()
const me = useMe()
const actions = useActions()
const { state, active, activeSeconds, clockedSeconds } = useNow()
const parkedList = data.list<Task>('tasks', { status: 'parked' })
const goals = data.list<Goal>('goals')

// the order being saved, shown until the server has it
const order = ref<string[] | null>(null)
const queue = computed(() => {
  const q = state.data?.queue ?? []
  const o = order.value
  return o ? [...q].sort((a, b) => o.indexOf(a.id) - o.indexOf(b.id)) : q
})
const leftover = computed(() => state.data?.leftover ?? [])
const doneToday = computed(() => state.data?.doneToday ?? [])
const parked = computed(() => parkedList.items.filter(t => !t.parkUntil || t.parkUntil > me.today))
const doneSeconds = computed(() => doneToday.value.reduce((n, t) => n + t.todaySeconds, 0))

// The right pane shows the picked task, else the running one, else the next.
const pickedId = ref<string | null>(null)
const all = computed(() => [...(active.value ? [active.value] : []), ...queue.value, ...leftover.value, ...doneToday.value, ...parked.value])
const selected = computed(() => all.value.find(t => t.id === pickedId.value) ?? active.value ?? queue.value[0] ?? null)
const isActive = computed(() => !!selected.value && selected.value.id === active.value?.id)
// a running task's total keeps counting
const totalSeconds = computed(() => !selected.value ? 0 : selected.value.totalSeconds + (isActive.value ? activeSeconds.value - selected.value.todaySeconds : 0))
const goalTitle = computed(() => goals.items.find(g => g.id === selected.value?.goalId)?.title)

// add
const title = ref('')
async function add(start: boolean) {
  const t = title.value.trim()
  if (!t) return
  title.value = ''
  const saved = await actions.addTask({ title: t, start }).catch(() => undefined)
  if (saved && start) pickedId.value = saved.id
}

// reorder
let moves = 0
async function move(i: number, delta: number) {
  const list = [...queue.value]
  const [t] = list.splice(i, 1)
  list.splice(i + delta, 0, t!)
  order.value = list.map(t => t.id)
  const mine = ++moves
  await actions.reorderTasks(order.value).catch(() => {})
  if (mine === moves) order.value = null
}
const dragging = ref<number | null>(null)
function drop(i: number) {
  const from = dragging.value
  dragging.value = null
  if (from === null || from === i) return
  move(from, i - from)
}

// actions on the selected task
const go = (to: Task['status'], extra = {}) => selected.value && actions.transitionTask(selected.value.id, to, extra).catch(() => {})
const tomorrow = computed(() => addDays(me.today, 1))
const nextWeek = computed(() => addDays(weekStartOf(me.today, me.weekStart), 7))
const parkDateOpen = ref(false)
const parkDate = ref('')
function parkOn() {
  if (!parkDate.value) return
  go('parked', { parkUntil: parkDate.value })
  parkDateOpen.value = false
}

const { text: notes, field: notesField } = useAutosave(
  () => selected.value?.id, () => selected.value?.notes ?? '',
  (id, text) => actions.updateTask(id, { notes: text || null }).catch(() => {}),
)

const editOpen = ref(false)
const editId = ref<string | null>(null)
function edit(t: Task) {
  editId.value = t.id
  editOpen.value = true
}
const moveAllToday = () => leftover.value.forEach(t => actions.updateTask(t.id, { plannedFor: me.today }).catch(() => {}))
</script>

<template>
  <div>
    <h1 class="sr-only">Now</h1>
    <NowAlerts class="mb-4 max-w-[800px]" />
    <LoadState :state="state" :rows="4">
      <div class="grid gap-4 md:grid-cols-[minmax(0,340px)_1fr] items-start">
        <!-- the day's tasks -->
        <div class="min-w-0 order-2 md:order-1">
          <form class="mb-3" @submit.prevent="add(false)">
            <label for="task-title" class="sr-only">Add for later today</label>
            <input
              id="task-title" v-model="title" class="field" placeholder="Add for later today" maxlength="200" autocomplete="off"
              data-shortcut="new" @keydown.enter.shift.prevent="add(true)"
            >
          </form>
          <ol class="flex flex-col gap-1" aria-label="Today">
            <TaskRow v-if="active" :task="active" kind="active" :seconds="activeSeconds" :selected="selected?.id === active.id" @select="pickedId = active.id" @edit="edit(active)" />
            <TaskRow
              v-for="(t, i) in queue" :key="t.id" :task="t" kind="queue" :selected="selected?.id === t.id" :first="i === 0" :last="i === queue.length - 1"
              draggable="true" :class="dragging === i && 'opacity-50'"
              @select="pickedId = t.id" @edit="edit(t)" @move="move(i, $event)"
              @dragstart="dragging = i" @dragend="dragging = null" @dragover.prevent @drop.prevent="drop(i)"
            />
          </ol>
          <p v-if="!active && !queue.length" class="meta px-3 py-2">Nothing planned for today.</p>

          <section v-if="leftover.length" class="mt-5">
            <div class="flex items-center justify-between px-3 mb-1">
              <h2 class="font-semibold">From earlier</h2>
              <button type="button" class="btn btn-quiet -mr-2" @click="moveAllToday">Move all to today</button>
            </div>
            <ol class="flex flex-col gap-1">
              <TaskRow v-for="t in leftover" :key="t.id" :task="t" kind="leftover" :selected="selected?.id === t.id" @select="pickedId = t.id" @edit="edit(t)" />
            </ol>
          </section>

          <details v-if="doneToday.length" class="mt-5">
            <summary class="cursor-pointer font-medium px-3 py-2 select-none">Done today · {{ formatDuration(doneSeconds) }}</summary>
            <ol class="flex flex-col gap-1">
              <TaskRow v-for="t in doneToday" :key="t.id" :task="t" kind="done" :selected="selected?.id === t.id" @select="pickedId = t.id" @edit="edit(t)" />
            </ol>
          </details>
          <details v-if="parked.length" class="mt-1">
            <summary class="cursor-pointer font-medium px-3 py-2 select-none">Parked ({{ parked.length }})</summary>
            <ol class="flex flex-col gap-1">
              <TaskRow v-for="t in parked" :key="t.id" :task="t" kind="parked" :selected="selected?.id === t.id" @select="pickedId = t.id" @edit="edit(t)" />
            </ol>
          </details>
        </div>

        <!-- the task in hand -->
        <section class="card p-4 sm:p-5 order-1 md:order-2 min-w-0" aria-label="Task">
          <div class="flex flex-wrap items-center justify-between gap-2 meta mb-3">
            <span v-if="state.data?.clock">Clocked in {{ clockTime(state.data.clock.since) }} · {{ formatDuration(clockedSeconds) }} today</span>
            <span v-else>{{ clockedSeconds ? `${formatDuration(clockedSeconds)} today` : 'Not clocked in' }}</span>
            <button v-if="state.data?.clock" type="button" class="btn btn-secondary" @click="actions.clockOut().catch(() => {})">Clock out</button>
            <button v-else type="button" class="btn btn-secondary" @click="actions.clockIn().catch(() => {})">Clock in</button>
          </div>

          <template v-if="selected">
            <h2 class="text-title font-semibold break-words">{{ selected.title }}</h2>
            <p class="meta mt-1">
              <span v-if="goalTitle">{{ goalTitle }} · </span>
              <span v-if="selected.estimateMin">estimate {{ formatDuration(selected.estimateMin * 60) }} · </span>
              <span>{{ formatDuration(totalSeconds) }} in total</span>
            </p>
            <div v-if="isActive" class="font-display text-[56px] sm:text-[64px] leading-none font-semibold tabular-nums my-6" role="timer" aria-live="off">{{ formatTimer(activeSeconds) }}</div>
            <div v-else class="h-6" />

            <div class="flex flex-wrap items-center gap-2">
              <template v-if="selected.status === 'done' || selected.status === 'dropped'">
                <button type="button" class="btn btn-secondary" @click="go('open')">Reopen</button>
              </template>
              <template v-else>
                <button v-if="isActive" type="button" class="btn btn-primary" @click="go('open')">Pause</button>
                <button v-else type="button" class="btn btn-primary" @click="go('active')">Start</button>
                <span class="inline-flex">
                  <button type="button" class="btn btn-secondary rounded-r-none" @click="go('done')">Finish</button>
                  <DropdownMenuRoot>
                    <DropdownMenuTrigger class="btn btn-secondary btn-icon rounded-l-none -ml-px" aria-label="More ways to finish">
                      <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M3 4.5 6 7.5 9 4.5" fill="none" stroke="currentColor" stroke-width="1.5" /></svg>
                    </DropdownMenuTrigger>
                    <DropdownMenuPortal>
                      <DropdownMenuContent class="menu" align="start" :side-offset="4">
                        <DropdownMenuItem class="menu-item" @select="go('done', { log: true })">Finish and add to the log</DropdownMenuItem>
                        <DropdownMenuItem class="menu-item" @select="go('dropped')">Drop</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenuPortal>
                  </DropdownMenuRoot>
                </span>
                <DropdownMenuRoot v-if="selected.status !== 'parked'">
                  <DropdownMenuTrigger class="btn btn-secondary">Park</DropdownMenuTrigger>
                  <DropdownMenuPortal>
                    <DropdownMenuContent class="menu" align="start" :side-offset="4">
                      <DropdownMenuItem class="menu-item" @select="go('parked', { parkUntil: tomorrow })">Until tomorrow</DropdownMenuItem>
                      <DropdownMenuItem class="menu-item" @select="go('parked', { parkUntil: nextWeek })">Until next week</DropdownMenuItem>
                      <DropdownMenuItem class="menu-item" @select="parkDate = tomorrow; parkDateOpen = true">Until a date…</DropdownMenuItem>
                      <DropdownMenuSeparator class="h-px bg-line my-1" />
                      <DropdownMenuItem class="menu-item" @select="go('parked')">No date</DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenuPortal>
                </DropdownMenuRoot>
              </template>
              <button type="button" class="btn btn-quiet" @click="edit(selected)">Edit</button>
              <button v-if="isActive" type="button" class="btn btn-quiet ml-auto" @click="openFocus">Focus <kbd class="kbd">g f</kbd></button>
            </div>

            <label for="task-notes" class="sr-only">Notes</label>
            <textarea id="task-notes" v-model="notes" class="field mt-5 h-28 py-2 resize-y" placeholder="Notes" maxlength="5000" v-bind="notesField" />
          </template>
          <p v-else class="text-muted py-6">Nothing running. Add a task, then press Shift Enter to start it.</p>
        </section>
      </div>
    </LoadState>

    <AppDialog v-model:open="parkDateOpen" title="Park until">
      <form class="flex gap-2" @submit.prevent="parkOn">
        <label for="park-date" class="sr-only">Date</label>
        <input id="park-date" v-model="parkDate" type="date" class="field" :min="tomorrow" required>
        <button type="submit" class="btn btn-primary">Park</button>
      </form>
    </AppDialog>
    <TaskDialog v-if="editId" :key="editId" v-model:open="editOpen" :task-id="editId" />
  </div>
</template>
