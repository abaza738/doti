import { defineStore } from 'pinia'
import type { Me, MeUpdate } from '~/types'
import { todayIn } from '~/utils/dates'

const THEME_KEY = 'wl-theme'

export const useMe = defineStore('me', () => {
  const me = ref<Me | null>(null)
  const loaded = ref(false)
  const now = ref(new Date())
  if (import.meta.client) setInterval(() => (now.value = new Date()), 60_000)

  /** The user's local today, recomputed every minute. */
  const today = computed(() => todayIn(me.value?.timeZone ?? Intl.DateTimeFormat().resolvedOptions().timeZone, now.value))
  const weekStart = computed(() => me.value?.weekStart ?? 1)

  async function load() {
    // No hint cookie means no session: skip the call (and its 401 in the console).
    if (!/(^|;\s*)wl_signed_in=1/.test(document.cookie)) {
      me.value = null
      loaded.value = true
      applyTheme()
      return
    }
    try {
      me.value = await useApi().get<Me>('/api/me')
    } catch {
      me.value = null
    }
    loaded.value = true
    applyTheme()
  }

  async function update(change: MeUpdate) {
    const before = me.value
    if (before) me.value = { ...before, ...change } as Me
    applyTheme()
    try {
      me.value = await useApi().patch<Me>('/api/me', change)
    } catch (e) {
      me.value = before
      applyTheme()
      throw e
    }
  }

  function applyTheme() {
    if (import.meta.server) return
    const theme = me.value?.theme ?? localStorage.getItem(THEME_KEY) ?? 'system'
    localStorage.setItem(THEME_KEY, theme)
    const dark = theme === 'dark' || (theme === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
    document.documentElement.classList.toggle('dark', dark)
  }
  if (import.meta.client) matchMedia('(prefers-color-scheme: dark)').addEventListener('change', applyTheme)

  return { me, loaded, today, weekStart, load, update, applyTheme }
})
