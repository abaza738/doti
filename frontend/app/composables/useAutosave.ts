/** Text that saves itself: a second after typing stops, on blur, when another
 * record takes its place, and when the page is left or closed. Text from the
 * server replaces it only while the user is not in the field. */
export function useAutosave(id: () => string | undefined, saved: () => string, save: (id: string, text: string) => unknown) {
  const text = ref('')
  let of: string | undefined
  let dirty = false
  let focused = false
  let timer: ReturnType<typeof setTimeout> | undefined

  function flush() {
    clearTimeout(timer)
    if (!dirty || !of) return
    dirty = false
    save(of, text.value)
  }
  function sync() {
    if (id() !== of) {
      flush()
      of = id()
      text.value = saved()
    } else if (!dirty && !focused) {
      text.value = saved()
    }
  }
  watch([id, saved], sync, { immediate: true })
  onMounted(() => window.addEventListener('pagehide', flush))
  onBeforeUnmount(() => {
    window.removeEventListener('pagehide', flush)
    flush()
  })

  /** Bind to the field next to v-model. */
  const field = {
    onInput() {
      dirty = true
      clearTimeout(timer)
      timer = setTimeout(flush, 1000)
    },
    onFocus() { focused = true },
    onBlur() {
      focused = false
      flush()
    },
  }
  return { text, field }
}
