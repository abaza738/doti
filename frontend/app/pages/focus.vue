<script setup lang="ts">
// Full-screen view of the task in hand: clock, timer, buttons, next task.
import { clockTime, formatDuration, formatTimer } from '~/utils/time'

definePageMeta({ layout: false })
useEvents() // live sync; the default layout is not mounted here

const conn = useConnection()
const data = useData()
const { state, active, activeSeconds, clockedSeconds, next, now } = useNow()
const actions = useActions()

const go = (to: 'open' | 'done' | 'parked' | 'active', id = active.value?.id) => id && actions.transitionTask(id, to).catch(() => {})
const pauseOrResume = () => (active.value ? go('open') : next.value && go('active', next.value.id))
const startNext = () => next.value && go('active', next.value.id)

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
  await actions.addTask({ title: t, start: true }).catch(() => {})
}

// Tab title shows the timer, so it can be seen from other tabs.
useHead({ title: () => (active.value ? `${formatTimer(activeSeconds.value)} · ${active.value.title}` : 'Focus') })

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
const touch = () => { lastInput.value = Date.now() }

function onKey(e: KeyboardEvent) {
  touch()
  const el = e.target as HTMLElement
  if (e.metaKey || e.ctrlKey || e.altKey || el.matches('input, textarea')) return
  if ((e.key === ' ' || e.key === 'Enter') && el.closest('button, a')) return // the focused control acts
  const keys: Record<string, () => unknown> = { ' ': pauseOrResume, 'Enter': () => go('done'), 'p': () => go('parked'), 'n': startNext, 'Escape': exit }
  const fn = keys[e.key]
  if (!fn) return
  e.preventDefault()
  fn()
}
let tick: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  tick = setInterval(() => { now.value = Date.now() }, 1000) // the wall clock runs even when no task does
  wake()
  window.addEventListener('keydown', onKey)
  window.addEventListener('pointermove', touch)
  document.addEventListener('visibilitychange', wake)
  document.addEventListener('fullscreenchange', onFullscreen)
})
onBeforeUnmount(() => {
  gone = true
  clearInterval(tick)
  lock?.release().catch(() => {})
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('pointermove', touch)
  document.removeEventListener('visibilitychange', wake)
  document.removeEventListener('fullscreenchange', onFullscreen)
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {}) // left with the Back button
})
</script>

<template>
  <div class="chrome min-h-dvh relative">
    <h1 class="sr-only">Focus</h1>
    <div v-if="conn.offline.value" role="alert" class="absolute top-0 inset-x-0 z-20 bg-ink text-bg text-center text-meta font-medium py-2 px-4">
      Can't reach the server. Retrying.
    </div>
    <NowAlerts class="absolute top-16 sm:top-4 left-1/2 -translate-x-1/2 w-[min(560px,calc(100%-2rem))] z-10" />
    <button type="button" class="btn btn-quiet absolute top-4 right-4 z-10" @click="exit">Exit <kbd class="kbd">Esc</kbd></button>
    <main class="focus-body min-h-dvh grid place-items-center p-6 pt-24 text-center" :class="idle && 'is-idle'" :style="{ transform: drift }">
      <div class="max-w-[760px] w-full">
        <p class="meta mb-6">{{ clockTime(now) }} · {{ formatDuration(clockedSeconds) }} today</p>
        <template v-if="active">
          <h2 class="focus-title font-display font-semibold break-words">{{ active.title }}</h2>
          <div class="focus-timer font-display font-semibold tabular-nums my-8" role="timer" aria-live="off">{{ formatTimer(activeSeconds) }}</div>
          <div class="flex flex-wrap justify-center gap-2">
            <button type="button" class="btn btn-primary" @click="go('open')">Pause <kbd class="kbd">Space</kbd></button>
            <button type="button" class="btn btn-secondary" @click="go('done')">Finish <kbd class="kbd">Enter</kbd></button>
            <button type="button" class="btn btn-secondary" @click="go('parked')">Park <kbd class="kbd">P</kbd></button>
            <button v-if="next" type="button" class="btn btn-secondary" @click="startNext">Next <kbd class="kbd">N</kbd></button>
          </div>
          <p v-if="next" class="meta mt-10">Next: {{ next.title }}</p>
        </template>
        <template v-else-if="next">
          <p class="text-section text-muted mb-3">Up next</p>
          <h2 class="focus-title font-display font-semibold break-words mb-8">{{ next.title }}</h2>
          <button type="button" class="btn btn-primary" @click="startNext">Start <kbd class="kbd">Space</kbd></button>
        </template>
        <form v-else-if="state.data" class="flex gap-2 max-w-[440px] mx-auto" @submit.prevent="add">
          <label for="focus-add" class="sr-only">What are you working on?</label>
          <input id="focus-add" v-model="title" class="field" placeholder="What are you working on?" maxlength="200" autocomplete="off">
          <button type="submit" class="btn btn-primary">Start</button>
        </form>
        <p v-else-if="state.status === 'error'">{{ state.error }} <button type="button" class="btn btn-secondary ml-2" @click="data.retry(state)">Retry</button></p>
      </div>
    </main>
    <ToastRegion />
  </div>
</template>

<style scoped>
.focus-title { font-size: var(--fs-focus-title); line-height: 1.15; }
.focus-timer { font-size: var(--fs-focus-timer); line-height: 1; }
.focus-body { transition: opacity var(--t-focus-dim) ease; }
.focus-body.is-idle { opacity: var(--focus-dim); }
@media (prefers-reduced-motion: reduce) {
  .focus-body { transition: none; }
}
</style>
