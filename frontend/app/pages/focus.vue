<script setup lang="ts">
// Full-screen view of the day as one thread: the last finished tasks, the task
// in hand with its time, and what comes next.
import type { Entry } from '~/types'
import { clockTime, formatRunning, formatSpent, formatTimer } from '~/utils/time'

definePageMeta({ layout: false })
useEvents() // live sync; the default layout is not mounted here

const conn = useConnection()
const data = useData()
const { state, active, activeSeconds, done, now } = useNow()
const actions = useActions()
const me = useMe()

// A paused task stays in hand: it is back in the queue, but not always first.
const lastId = ref<string | null>(null)
watch(() => active.value?.id, (id) => { if (id) lastId.value = id }, { immediate: true })
const queue = computed(() => state.data?.queue ?? [])
const task = computed(() => active.value ?? queue.value.find(t => t.id === lastId.value) ?? queue.value[0] ?? null)
const ahead = computed(() => queue.value.filter(t => t.id !== task.value?.id))
const next = computed(() => ahead.value[0] ?? null)
const seconds = computed(() => (active.value ? activeSeconds.value : task.value?.todaySeconds ?? 0))
const begun = computed(() => !!active.value || seconds.value > 0)

// The same time again, large and barely lighter than the ground.
const figure = computed(() => {
  const [secs, ...rest] = formatTimer(seconds.value).split(':').reverse()
  const main = rest.reverse().join(':')
  const digits = Math.max(2, main.replace(':', '').length)
  // its width in em: figures 0.575, colon 0.28, then the gap and the small seconds
  return { main, secs, width: digits * 0.575 + (main.includes(':') ? 0.28 : 0) + 0.45 }
})

const go = (to: 'open' | 'done' | 'parked' | 'active', t: Entry | null = task.value) => t && actions.transitionEntry(t.id, to).catch(() => {})
const pauseOrResume = () => go(active.value ? 'open' : 'active')
const finish = () => begun.value && go('done')
const park = () => begun.value && go('parked')
const startNext = () => go('active', next.value)

// Finishing a task pulls the thread up by one.
const pulled = ref(false)
watch(() => [!!state.data, done.value.length] as const, ([, n], [had, was]) => { if (had && n > was) pulled.value = true })

// Full screen and Focus go together: the browser's own Esc, which the page
// never sees as a key, leaves both.
const leave = () => navigateTo('/now')
const exit = () => (document.fullscreenElement ? document.exitFullscreen().catch(leave) : leave())
function onFullscreen() { if (!document.fullscreenElement) leave() }

const title = ref('')
async function add() {
  const t = title.value.trim()
  if (!t) return
  title.value = ''
  await actions.createEntry({ text: t, status: 'active' }).catch(() => {})
}

// Tab title shows the timer, so it can be seen from other tabs.
useHead({ title: () => (active.value ? `${formatTimer(activeSeconds.value)} · ${active.value.text}` : 'Focus') })

// Keep the screen awake while the page is open.
// The browser drops the lock whenever the tab is hidden, so ask again each time.
let lock: WakeLockSentinel | null = null
let gone = false
async function wake() {
  if (document.visibilityState !== 'visible' || !('wakeLock' in navigator) || (lock && !lock.released)) return
  lock = await navigator.wakeLock.request('screen').catch(() => null)
  if (gone) lock?.release().catch(() => {})
}

// Against burn-in: after IDLE_MS without input, dim and drift a few px each minute.
const IDLE_MS = 10 * 60_000
const lastInput = ref(Date.now())
const idle = computed(() => now.value - lastInput.value > IDLE_MS)
const drift = computed(() => {
  if (!idle.value) return 'none'
  const step = Math.floor(now.value / 60_000)
  const x = ((step * 37) % 17) - 8 // -8..8, a new spot each minute
  const y = ((step * 53) % 17) - 8
  return `translate(calc(var(--focus-drift) * ${x / 8}), calc(var(--focus-drift) * ${y / 8}))`
})

// The controls show while the pointer or keyboard is in use, and while nothing runs.
const BAR_MS = 2400
const near = ref(true)
const quiet = computed(() => !!active.value && !near.value)
let hide: ReturnType<typeof setTimeout> | undefined
function touch() {
  lastInput.value = Date.now()
  near.value = true
  clearTimeout(hide)
  hide = setTimeout(() => { near.value = false }, BAR_MS)
}

function onKey(e: KeyboardEvent) {
  touch()
  const el = e.target as HTMLElement
  if (e.metaKey || e.ctrlKey || e.altKey || el.matches('input, textarea')) return
  if ((e.key === ' ' || e.key === 'Enter') && el.closest('button, a')) return // the focused control acts
  const keys: Record<string, () => unknown> = { ' ': pauseOrResume, 'Enter': finish, 'p': park, 'n': startNext, 'Escape': exit }
  const fn = keys[e.key]
  if (!fn) return
  e.preventDefault()
  fn()
}
onMounted(() => {
  wake()
  touch()
  window.addEventListener('keydown', onKey)
  window.addEventListener('pointermove', touch)
  window.addEventListener('pointerdown', touch)
  document.addEventListener('visibilitychange', wake)
  document.addEventListener('fullscreenchange', onFullscreen)
})
onBeforeUnmount(() => {
  gone = true
  lock?.release().catch(() => {})
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('pointermove', touch)
  window.removeEventListener('pointerdown', touch)
  clearTimeout(hide)
  document.removeEventListener('visibilitychange', wake)
  document.removeEventListener('fullscreenchange', onFullscreen)
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {}) // left with the Back button
})
</script>

<template>
  <div class="chrome focus" :class="{ 'is-quiet': quiet, 'is-paused': !active }">
    <h1 class="sr-only">Focus</h1>
    <div v-if="conn.offline.value" role="alert" class="absolute top-0 inset-x-0 z-20 bg-ink text-bg text-center text-meta font-medium py-2 px-4">
      Can't reach the server. Retrying.
    </div>
    <NowAlerts class="absolute top-16 sm:top-4 left-1/2 -translate-x-1/2 w-[min(560px,calc(100%-2rem))] z-10" />
    <main class="thread" :class="idle && 'is-idle'" :style="{ transform: drift }">
      <div v-if="begun" class="figure font-display font-medium" aria-hidden="true" :style="{ '--w': figure.width }">
        <Transition name="turn" mode="out-in"><span :key="figure.main">{{ figure.main }}</span></Transition>
        <span class="figure-secs">{{ figure.secs }}</span>
      </div>
      <time class="side clock">{{ clockTime(now, me.timeZone) }}</time>

      <ol class="past" :class="pulled && 'is-pulled'" aria-label="Done today" @animationend="pulled = false">
        <li v-for="t in done.slice(-2)" :key="t.id" class="row side">
          <i class="bead" /><span class="truncate">{{ t.text }}</span><span v-if="t.todaySeconds" class="shrink-0">{{ formatSpent(t.todaySeconds) }}</span>
        </li>
      </ol>
      <section class="row in-hand font-display" :class="pulled && 'is-pulled'">
        <template v-if="task">
          <i class="bead" />
          <h2 class="title line-clamp-3 break-words" :class="task.text.length > 60 && 'is-long'">{{ task.text }}</h2>
          <div v-if="begun" class="timer tabular-nums" :role="active ? 'timer' : undefined" aria-live="off">{{ formatRunning(seconds) }}</div>
        </template>
        <form v-else-if="state.data" @submit.prevent="add">
          <i class="bead" />
          <label for="focus-add" class="sr-only">What are you working on?</label>
          <input id="focus-add" v-model="title" class="title ask" placeholder="What are you working on?" maxlength="1000" autocomplete="off" enterkeyhint="go">
        </form>
        <p v-else-if="state.status === 'error'" class="font-sans">{{ state.error }} <button type="button" class="btn btn-secondary ml-2" @click="data.retry(state)">Retry</button></p>
      </section>
      <ol class="ahead" :class="pulled && 'is-pulled'" aria-label="Next">
        <li v-for="t in ahead.slice(0, 2)" :key="t.id" class="row side"><i class="bead" /><span class="truncate">{{ t.text }}</span></li>
      </ol>
    </main>

    <!-- a click leaves no focus behind, so Space goes on meaning Pause -->
    <div class="bar" @mousedown.prevent>
      <template v-if="task">
        <button type="button" class="btn btn-quiet is-main" @click="pauseOrResume">{{ active ? 'Pause' : 'Start' }} <kbd class="kbd">Space</kbd></button>
        <template v-if="begun">
          <button type="button" class="btn btn-quiet" @click="finish">Finish <kbd class="kbd">Enter</kbd></button>
          <button type="button" class="btn btn-quiet" @click="park">Park <kbd class="kbd">P</kbd></button>
        </template>
        <button v-if="next" type="button" class="btn btn-quiet" @click="startNext"><span class="truncate">Next<span class="next-name">: {{ next.text }}</span></span> <kbd class="kbd">N</kbd></button>
      </template>
      <button type="button" class="btn btn-quiet" @click="exit">Exit <kbd class="kbd">Esc</kbd></button>
    </div>
    <ToastRegion />
  </div>
</template>

<style scoped>
/* The page's own chrome colours; buttons, keys and alerts follow. */
.focus {
  --chrome: var(--focus-ground); --chrome-ink: var(--focus-ink); --chrome-muted: var(--focus-quiet); --chrome-field: var(--focus-line);
  --x: 26vw; --in: 36px; --edge-gap: 40px; --foot: 104px;
  position: relative; height: 100dvh; overflow: clip;
}
.is-quiet { cursor: none; }
.side { font-size: var(--fs-focus-side); line-height: 1.3; font-weight: 500; color: var(--muted); }
.clock { position: absolute; top: calc(var(--edge-gap) - 4px); right: var(--edge-gap); }

.thread { position: relative; height: 100%; display: flex; flex-direction: column; transition: opacity var(--t-focus-dim) ease; }
.thread.is-idle { opacity: var(--focus-dim); }
/* the thread; its last stretch gives way to the controls */
.thread::before, .thread::after { content: ''; position: absolute; left: calc(var(--x) - 1px); width: 2px; top: 0; bottom: var(--foot); background: var(--focus-line); }
.thread::after { top: auto; bottom: 0; height: var(--foot); transition: opacity var(--t-focus-bar) var(--ease-out); }
.focus:not(.is-quiet) .thread::after { opacity: 0; }
.past, .ahead { position: relative; flex: 1 1 0; min-height: 0; overflow: hidden; display: flex; flex-direction: column; gap: 30px; }
.past { justify-content: flex-end; padding-bottom: 56px; }
.ahead { padding-top: 56px; }
.row { position: relative; padding-left: calc(var(--x) + var(--in)); padding-right: 8vw; }
.row.side { display: flex; gap: 14px; flex: none; }
/* the ring of ground round a bead parts the thread */
.bead { position: absolute; left: calc(var(--x) - 5px); top: 7px; width: 10px; height: 10px; border-radius: 50%; background: var(--focus-bead); box-shadow: 0 0 0 6px var(--focus-ground); }
.ahead .bead { background: var(--focus-ground); border: 2px solid var(--focus-bead); }
.in-hand .bead { left: calc(var(--x) - 4px); top: 8px; bottom: 6px; width: 8px; height: auto; border-radius: 4px; background: var(--accent); }
.is-paused .in-hand .bead { background: var(--focus-ground); border: 2px solid var(--muted); }

.title, .timer { max-width: 760px; font-size: var(--fs-focus); line-height: 1.16; letter-spacing: -0.012em; }
.title { font-weight: 500; padding-bottom: 0.12em; text-wrap: balance; }
.title.is-long { font-size: var(--fs-focus-long); line-height: 1.24; }
.timer { font-weight: 400; color: var(--focus-timer); margin-top: 2px; }
.is-paused .title, .is-paused .timer { color: var(--muted); }
.ask { display: block; width: 100%; background: none; outline: none; caret-color: var(--accent); }
.focus .ask { color: var(--ink); }
.ask::placeholder { color: var(--muted); opacity: 1; }

/* Figures of Funnel Display: capitals 0.675em tall, sitting 0.0375em low in the line. */
.figure {
  position: absolute; right: var(--edge-gap); bottom: var(--edge-gap); display: flex; gap: 0.05em;
  font-size: min(60dvh / 0.675, var(--figure-room, 60vw) / var(--w)); line-height: 0.675; color: var(--focus-figure); user-select: none;
}
.figure > span { display: block; position: relative; top: -0.0375em; }
.figure > .figure-secs { font-size: 0.34em; }
.is-paused .figure { color: transparent; -webkit-text-stroke: 1.5px var(--focus-line); }
/* each minute the figure sinks off the page and the next one comes up */
.turn-leave-active { transition: transform var(--t-focus-sink) cubic-bezier(0.6, 0, 0.9, 0.5); }
.turn-enter-active { transition: transform var(--t-focus-rise) var(--ease-out); }
.turn-leave-to, .turn-enter-from { transform: translateY(100dvh); }

.is-pulled { animation: pull var(--t-focus-pull) var(--ease-out); }
@keyframes pull { from { transform: translateY(72px); opacity: 0.2; } }

.bar { position: absolute; inset-inline: 0; bottom: 48px; width: max-content; max-width: calc(100% - 24px); margin: 0 auto; display: flex; gap: 2px; transition: opacity var(--t-focus-bar) var(--ease-out); }
.is-quiet .bar:not(:focus-within) { opacity: 0; }
.bar .btn { padding: 0 12px; min-width: 0; color: var(--focus-timer); }
.bar .btn.is-main { background: var(--focus-line); color: var(--ink); }
.bar .btn .truncate { max-width: 260px; }
.bar .kbd { background: none; border-color: color-mix(in srgb, var(--focus-line) 85%, var(--ink)); color: inherit; }
@media (pointer: fine) { .bar { --h-control: 40px; } }
@media (hover: hover) and (pointer: fine) {
  .bar .btn:hover { color: var(--ink); }
  .bar .btn.is-main:hover { background: color-mix(in srgb, var(--focus-line) 90%, var(--ink)); }
}

@media (max-width: 960px) {
  .focus { --x: 32px; --in: 22px; --edge-gap: 24px; --figure-room: calc(100vw - 80px); --fs-focus: 30px; --fs-focus-long: 23px; --fs-focus-side: 16px; }
  .row { padding-right: 20px; }
  .bead { top: 5px; }
}
/* phones: no pointer to bring the controls back, so they always show */
@media (hover: none), (max-width: 640px) {
  .focus { --foot: -72px; }
  .thread { height: calc(100% - 72px); }
  .thread::after { display: none; }
  .bar, .is-quiet .bar:not(:focus-within) { bottom: 16px; opacity: 1; }
  .bar .kbd, .next-name { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .thread, .thread::after, .bar, .turn-leave-active, .turn-enter-active { transition: none; }
  .is-pulled { animation-duration: 1ms; } /* instant, but still run: its end is what settles it */
}
</style>
