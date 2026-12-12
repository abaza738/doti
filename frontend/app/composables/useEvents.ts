import type { ChangeEvent } from '~/types'

const STALE_MS = 60_000 // the server pings every 25 s
let opened = false // since the app started

/** Live updates: one SSE stream while the tab is visible. Each event names
 * the resource that changed; the cache refetches just that. */
export function useEvents() {
  const base = useRuntimeConfig().public.apiBase
  const data = useData()
  const badges = useBadges()
  const me = useMe()
  let es: EventSource | null = null
  let attempt = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let watchdog: ReturnType<typeof setInterval> | undefined
  let heard = 0

  function open() {
    if (es || document.visibilityState !== 'visible') return
    es = new EventSource(base + '/api/events', { withCredentials: true })
    heard = Date.now()
    es.onopen = () => {
      attempt = 0
      heard = Date.now()
      if (opened) data.refetchAll() // whatever changed while no stream was open
      opened = true
    }
    es.addEventListener('ping', () => { heard = Date.now() })
    es.onmessage = (msg) => {
      heard = Date.now()
      const ev = JSON.parse(msg.data) as ChangeEvent
      if (ev.resource === 'me') me.load()
      else data.refetch(ev.resource)
      badges.refetch()
    }
    es.onerror = () => {
      opened = true
      me.load() // the stream also ends with the session
      close()
      // back off 1s, 2s, 4s ... up to 30s
      timer = setTimeout(open, Math.min(30_000, 1000 * 2 ** attempt++))
    }
  }

  function close() {
    clearTimeout(timer)
    es?.close()
    es = null
  }

  // After sleep or a network change the stream can be dead without an error.
  function check() {
    if (!es || Date.now() - heard < STALE_MS) return
    close()
    open()
  }

  // a new day moves what is due, left over and counted
  watch(() => me.today, () => data.refetchAll())

  function onVisibility() {
    if (document.visibilityState === 'visible') {
      open()
      data.refetchAll()
    } else {
      close()
    }
  }

  onMounted(() => {
    open()
    watchdog = setInterval(check, 10_000)
    document.addEventListener('visibilitychange', onVisibility)
  })
  onBeforeUnmount(() => {
    clearInterval(watchdog)
    close()
    document.removeEventListener('visibilitychange', onVisibility)
  })
}
