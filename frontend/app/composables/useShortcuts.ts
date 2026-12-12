import type { Ref } from 'vue'

// Every keyboard shortcut in the app. ShortcutsDialog lists them.
const GO: Record<string, string> = { n: '/now', l: '/log', p: '/people', o: '/goals', w: '/wins', r: '/review', s: '/settings', f: '/focus' }
const TABS = ['/now', '/log', '/people', '/goals', '/wins', '/review']

/** Overlays opened from the keyboard or the command palette. SPA only, so module state is safe. */
export const overlays = {
  help: ref(false),
  palette: ref(false),
  quickLog: ref(false),
  addPerson: ref(false),
}

function typing(el: EventTarget | null) {
  const t = el as HTMLElement | null
  return !!t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))
}

export function focusSearch() {
  document.getElementById('global-search')?.focus()
}

/** Focus the page's add form, waiting a few frames for a page that is still rendering. */
export function focusNew(tries = 30) {
  const el = document.querySelector<HTMLElement>('[data-shortcut="new"]')
  if (el) el.focus()
  else if (tries > 0) requestAnimationFrame(() => focusNew(tries - 1))
}

/** Open Focus full screen. Fullscreen needs the user's own click or key, so
 * it is asked for here, before the page changes. */
export function openFocus() {
  document.documentElement.requestFullscreen?.().catch(() => {})
  return navigateTo('/focus')
}

export function quickLog() {
  if (location.pathname === '/log') focusNew()
  else overlays.quickLog.value = true
}

export function toggleTheme() {
  const me = useMe()
  const dark = document.documentElement.classList.contains('dark')
  me.update({ theme: dark ? 'light' : 'dark' }).catch(() => {})
}

// ---------- Rows: j/k move between [data-row] elements, each row handles its own keys. ----------

const rows = () => [...document.querySelectorAll<HTMLElement>('[data-row]')].filter(r => r.offsetParent !== null)

/** Focus the row `dir` steps from the focused one (or the first/last when none is focused). */
export function stepRow(dir: 1 | -1, from = document.activeElement?.closest<HTMLElement>('[data-row]')) {
  const list = rows()
  if (!list.length) return
  const i = from ? list.indexOf(from) : -1
  const next = i < 0 ? list[dir > 0 ? 0 : list.length - 1] : list[Math.min(list.length - 1, Math.max(0, i + dir))]
  next?.focus({ preventScroll: true })
  next?.scrollIntoView({ block: 'nearest' })
}

/** When a focused row leaves the list (deleted, done in the Open view), focus moves to its neighbour. */
export function keepRowFocus(row: Ref<HTMLElement | undefined>) {
  onBeforeUnmount(() => {
    const el = row.value
    if (!el || el !== document.activeElement) return
    const list = rows()
    const i = list.indexOf(el)
    const next = list[i + 1] ?? list[i - 1]
    next?.focus({ preventScroll: true })
  })
}

/**
 * Keydown handler for a row. Fires only when the row itself has focus, so
 * buttons and fields inside it keep their keys. Keys are e.key values, with
 * 'Space' for ' ' and a 'Shift+' prefix for shifted arrows.
 */
export function rowKeys(map: Record<string, (() => void) | undefined>) {
  return (e: KeyboardEvent) => {
    if (e.target !== e.currentTarget || e.metaKey || e.ctrlKey || e.altKey) return
    const key = e.key === ' ' ? 'Space' : (e.shiftKey && e.key.startsWith('Arrow') ? 'Shift+' : '') + e.key
    const fn = map[key]
    if (!fn) return
    e.preventDefault()
    e.stopPropagation()
    fn()
  }
}

/** Global keys. Mounted once, in the default layout. */
export function useShortcuts() {
  const route = useRoute()
  const toasts = useToasts()
  let pendingG = 0

  function onKey(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey
    const dialog = !!document.querySelector('[role="dialog"], [role="alertdialog"]')
    if (mod && e.key.toLowerCase() === 'k' && !e.altKey && !e.shiftKey) {
      e.preventDefault()
      if (!dialog || overlays.palette.value) overlays.palette.value = !overlays.palette.value
      return
    }
    if (mod && e.key.toLowerCase() === 'z' && !e.shiftKey && !typing(e.target) && !dialog) {
      if (toasts.undoLast()) e.preventDefault()
      return
    }
    if (mod || e.altKey || typing(e.target) || dialog) return

    if (pendingG && Date.now() - pendingG < 1200 && GO[e.key]) {
      e.preventDefault()
      pendingG = 0
      if (e.key === 'f') openFocus()
      else navigateTo(GO[e.key]!)
      return
    }
    pendingG = 0

    const onRow = !!(document.activeElement as HTMLElement | null)?.matches('[data-row]')
    const idle = document.activeElement === document.body || onRow
    switch (e.key) {
      case 'j':
      case 'k':
        e.preventDefault()
        stepRow(e.key === 'j' ? 1 : -1)
        return
      case 'ArrowDown':
      case 'ArrowUp':
        // Arrows move between rows only from a row or the page itself; elsewhere they scroll.
        if (!idle || e.shiftKey) return
        e.preventDefault()
        stepRow(e.key === 'ArrowDown' ? 1 : -1)
        return
      case 'Escape':
        if (onRow) (document.activeElement as HTMLElement).blur()
        return
    }
    if (e.shiftKey && e.key !== '?') return
    if (/^[1-6]$/.test(e.key)) {
      e.preventDefault()
      navigateTo(TABS[Number(e.key) - 1]!)
      return
    }
    const act: Record<string, () => void> = {
      '/': focusSearch,
      'g': () => { pendingG = Date.now() },
      'n': focusNew,
      'c': quickLog,
      't': toggleTheme,
      '?': () => { overlays.help.value = true },
    }
    const fn = act[e.key]
    if (fn) {
      e.preventDefault()
      fn()
    }
  }
  // the quick-log dialog is pointless once you are on the log itself
  watch(() => route.path, () => { overlays.quickLog.value = false })
  onMounted(() => window.addEventListener('keydown', onKey))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
}
