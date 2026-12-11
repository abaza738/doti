/** With ?highlight=<id> in the URL, scroll to #item-<id> once it renders,
 * flash it, then drop the parameter. */
export function useHighlight(ready: () => boolean) {
  const route = useRoute()
  const router = useRouter()
  const id = computed(() => (typeof route.query.highlight === 'string' ? route.query.highlight : ''))

  watch([id, ready], async ([target, isReady]) => {
    if (!target || !isReady) return
    await nextTick()
    const el = document.getElementById('item-' + target)
    if (!el) return
    el.scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
    el.classList.remove('flash')
    void el.offsetWidth
    el.classList.add('flash')
    if (el.matches('[data-row]')) el.focus({ preventScroll: true }) // j/k and row keys carry on from here
    const { highlight: _, ...rest } = route.query
    router.replace({ query: rest })
  }, { immediate: true, flush: 'post' })
  return id
}
