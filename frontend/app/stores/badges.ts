import { defineStore } from 'pinia'
import type { Badges } from '~/types'

export const useBadges = defineStore('badges', () => {
  const badges = ref<Badges>({ overdueIOwe: 0, goalsMissingCheckin: 0, reviewDue: false, tasksLeftover: 0 })
  let pending: ReturnType<typeof setTimeout> | undefined
  let seq = 0

  /** Coalesces bursts of changes into one request. */
  function refetch() {
    clearTimeout(pending)
    pending = setTimeout(async () => {
      const mine = ++seq
      try {
        const fresh = await useApi().get<Badges>('/api/badges')
        if (mine === seq) badges.value = fresh
      } catch { /* the banner or a toast already says why */ }
    }, 150)
  }
  return { badges, refetch }
})
