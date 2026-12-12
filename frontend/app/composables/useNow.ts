import type { NowData } from '~/types'
import { betterOffset, countUp, elapsedSince, offsetFrom } from '~/utils/time'

/** A session running this long asks "Still on it?". */
export const LONG_RUN_S = 4 * 3600

// Shared by every component on screen (SPA only): one tick, one offset.
const now = ref(Date.now())
const offset = ref(0) // server clock minus device clock, ms
let measured: number | null = null
const confirmed = ref(0) // bumps when a long run is confirmed, so longRun recomputes
let tick: ReturnType<typeof setInterval> | undefined
let users = 0

const longRunKey = (taskId: string, since: string) => `longrun:${taskId}:${since}`

/** Now, on the server's clock. */
export const serverTime = () => new Date(Date.now() + offset.value).toISOString()

/** The Now tab's and Focus page's state: the /api/now data plus timers that
 * count from timestamps on the server's clock. */
export function useNow() {
  const data = useData()
  const state = data.query<NowData>('/api/now', {}, ['tasks', 'clock'])

  now.value = Date.now()
  // Measured when the data arrives, never later: the data is cached, so a page
  // opened later sees an old serverNow.
  watch(() => state.at, (at) => {
    if (at && state.data) offset.value = measured = betterOffset(measured, offsetFrom(state.data.serverNow, at))
  }, { immediate: true })

  const running = computed(() => !!state.data?.active || !!state.data?.clock)
  function sync() {
    if (running.value && !tick) tick = setInterval(() => { now.value = Date.now() }, 1000)
    if (!running.value && tick) { clearInterval(tick); tick = undefined }
  }
  onMounted(() => { users++; sync() })
  onBeforeUnmount(() => { if (--users === 0 && tick) { clearInterval(tick); tick = undefined } })
  watch(running, sync)

  /** A running total from the last answer, brought up to now. */
  const live = (seconds: number, since: string) => countUp(seconds, since, state.data!.serverNow, now.value, offset.value)
  const active = computed(() => state.data?.active ?? null)
  const sessionSeconds = computed(() => (active.value?.runningSince ? elapsedSince(active.value.runningSince, now.value, offset.value) : 0))
  /** Time on the running task today. */
  const activeSeconds = computed(() => (active.value ? live(active.value.todaySeconds, active.value.runningSince ?? state.data!.serverNow) : 0))
  const clockedSeconds = computed(() => (!state.data ? 0 : state.data.clock ? live(state.data.clockedSeconds, state.data.clock.since) : state.data.clockedSeconds))
  const next = computed(() => state.data?.queue[0] ?? null)
  const longRun = computed(() => {
    void confirmed.value
    const a = active.value
    if (!a?.runningSince || sessionSeconds.value < LONG_RUN_S) return false
    return import.meta.client && sessionStorage.getItem(longRunKey(a.id, a.runningSince)) === null
  })
  function confirmLongRun() {
    const a = active.value
    if (!a?.runningSince) return
    sessionStorage.setItem(longRunKey(a.id, a.runningSince), '1')
    confirmed.value++
  }

  return { state, now, offset, active, sessionSeconds, activeSeconds, clockedSeconds, next, longRun, confirmLongRun }
}
