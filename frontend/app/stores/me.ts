import { defineStore } from 'pinia'
import type { Me, MeUpdate } from '~/types'
import { ApiFailure } from '~/composables/useApi'
import { todayIn } from '~/utils/dates'

const THEME_KEY = 'doti-theme'

export const useMe = defineStore('me', () => {
  const me = ref<Me | null>(null)
  const loaded = ref(false)
  /** The first load found no server, so who is signed in is not known yet. */
  const unreachable = ref(false)
  const now = ref(new Date())
  if (import.meta.client) setInterval(() => (now.value = new Date()), 60_000)

  /** The zone from Settings; the device's until it is known, or when this browser does not know it. */
  const timeZone = computed(() => {
    const device = Intl.DateTimeFormat().resolvedOptions().timeZone
    try {
      return new Intl.DateTimeFormat('en', { timeZone: me.value?.timeZone ?? device }).resolvedOptions().timeZone
    } catch {
      return device
    }
  })
  /** The user's local today, recomputed every minute. */
  const today = computed(() => todayIn(timeZone.value, now.value))
  const weekStart = computed(() => me.value?.weekStart ?? 1)

  /** The session is over: a fresh start at sign-in, so nothing of it stays in memory. */
  const ended = () => location.assign('/sign-in')

  async function load() {
    // No hint cookie means no session: skip the call (and its 401 in the console).
    if (!/(^|;\s*)doti_signed_in=1/.test(document.cookie)) {
      if (me.value) return ended() // signed out in another tab
      me.value = null
      loaded.value = true
      applyTheme()
      return
    }
    try {
      me.value = await useApi().get<Me>('/api/me')
    } catch (e) {
      if (e instanceof ApiFailure && e.status === 401) {
        if (me.value) return ended()
        me.value = null
      } else if (!me.value) { // no answer is not "signed out": ask again
        unreachable.value = true
        setTimeout(load, 3000)
        return
      }
    }
    if (unreachable.value) {
      unreachable.value = false
      if (!me.value) navigateTo('/sign-in')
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

  return { me, loaded, unreachable, timeZone, today, weekStart, load, update, applyTheme }
})
