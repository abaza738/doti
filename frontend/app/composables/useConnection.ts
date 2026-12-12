/** Tracks whether the API is reachable; while it is not, pings /healthz
 * every 5 seconds and refreshes everything once it answers. Only that ping ends
 * it: were any good answer enough, one request that keeps failing would refetch
 * everything in a tight loop. */
const offline = ref(false)
let timer: ReturnType<typeof setInterval> | undefined

export function useConnection() {
  function markOnline() {
    if (!offline.value) return
    offline.value = false
    clearInterval(timer)
    timer = undefined
    useData().refetchAll()
  }
  function markOffline() {
    offline.value = true
    if (timer || import.meta.server) return
    const base = useRuntimeConfig().public.apiBase
    timer = setInterval(async () => {
      try {
        const r = await fetch(base + '/healthz', { credentials: 'omit' })
        if (r.ok) markOnline()
      } catch { /* still down */ }
    }, 5000)
  }
  return { offline: readonly(offline), markOffline }
}
