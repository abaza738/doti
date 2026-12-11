import type { ChangeEvent } from '~/types'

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

  function open() {
    if (es || document.visibilityState !== 'visible') return
    es = new EventSource(base + '/api/events', { withCredentials: true })
    es.onopen = () => { attempt = 0 }
    es.onmessage = (msg) => {
      const ev = JSON.parse(msg.data) as ChangeEvent
      if (ev.resource === 'me') me.load()
      else data.refetch(ev.resource)
      badges.refetch()
    }
    es.onerror = () => {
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
    document.addEventListener('visibilitychange', onVisibility)
  })
  onBeforeUnmount(() => {
    close()
    document.removeEventListener('visibilitychange', onVisibility)
  })
}
