import { defineStore } from 'pinia'
import type { Badges } from '~/types'

export const useBadges = defineStore('badges', () => {
  const badges = ref<Badges>({ overdueIOwe: 0, goalsMissingCheckin: 0, reviewDue: false })
  let pending: ReturnType<typeof setTimeout> | undefined

  /** Coalesces bursts of changes into one request. */
  function refetch() {
    clearTimeout(pending)
    pending = setTimeout(async () => {
      try {
        badges.value = await useApi().get<Badges>('/api/badges')
      } catch { /* the banner or a toast already says why */ }
    }, 150)
  }
  return { badges, refetch }
})
