<script setup lang="ts">
import { storeToRefs } from 'pinia'

const { badges } = storeToRefs(useBadges())
const route = useRoute()
const tabs = computed(() => [
  { to: '/now', label: 'Now', count: badges.value.tasksLeftover, hint: 'left over from earlier days' },
  { to: '/log', label: 'Daily log' },
  { to: '/people', label: 'People', count: badges.value.overdueIOwe, hint: 'overdue' },
  { to: '/goals', label: 'Goals', count: badges.value.goalsMissingCheckin, hint: 'without a check-in this month' },
  { to: '/wins', label: 'Review evidence' },
  { to: '/review', label: 'Weekly review', dot: badges.value.reviewDue },
])
const active = (to: string) => route.path === to || route.path.startsWith(to + '/')
</script>

<template>
  <nav aria-label="Main">
    <ul class="flex overflow-x-auto [scrollbar-width:none]">
      <li v-for="(t, i) in tabs" :key="t.to" class="shrink-0">
        <NuxtLink
          :to="t.to"
          :aria-current="active(t.to) ? 'page' : undefined"
          :aria-keyshortcuts="String(i + 1)"
          :title="`${t.label} (${i + 1})`"
          class="relative flex items-center gap-1.5 h-10 lg:h-12 px-2.5 font-medium whitespace-nowrap"
          :class="active(t.to) ? 'text-ink' : 'text-muted hover:text-ink'"
        >
          {{ t.label }}
          <span v-if="t.count" class="badge">{{ t.count }}<span class="sr-only"> {{ t.hint }}</span></span>
          <span v-if="t.dot" class="w-1.5 h-1.5 rounded-full bg-accent"><span class="sr-only">review due</span></span>
          <span v-if="active(t.to)" class="absolute left-2.5 right-2.5 bottom-0 h-0.5 bg-accent rounded-full" />
        </NuxtLink>
      </li>
    </ul>
  </nav>
</template>
