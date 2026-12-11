const GO: Record<string, string> = { l: '/log', p: '/people', o: '/goals', w: '/wins', r: '/review' }

function typing(el: EventTarget | null) {
  const t = el as HTMLElement | null
  return !!t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))
}

export function focusSearch() {
  document.getElementById('global-search')?.focus()
}

/** Global keys. Returns the open state of the shortcuts dialog. */
export function useShortcuts() {
  const helpOpen = ref(false)
  let pendingG = 0

  function onKey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      focusSearch()
      return
    }
    if (e.metaKey || e.ctrlKey || e.altKey || typing(e.target) || helpOpen.value) return
    if (document.querySelector('[role="dialog"], [role="alertdialog"]')) return
    if (pendingG && Date.now() - pendingG < 1200 && GO[e.key]) {
      e.preventDefault()
      pendingG = 0
      navigateTo(GO[e.key]!)
      return
    }
    pendingG = 0
    switch (e.key) {
      case '/':
        e.preventDefault()
        focusSearch()
        break
      case 'g':
        pendingG = Date.now()
        break
      case 'n': {
        const el = document.querySelector<HTMLElement>('[data-shortcut="new"]')
        if (el) {
          e.preventDefault()
          el.focus()
        }
        break
      }
      case '?':
        e.preventDefault()
        helpOpen.value = true
        break
    }
  }
  onMounted(() => window.addEventListener('keydown', onKey))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
  return helpOpen
}
