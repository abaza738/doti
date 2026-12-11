<script setup lang="ts">
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuSeparator, DropdownMenuTrigger } from 'reka-ui'

const me = useMe()
const api = useApi()
const initials = computed(() => {
  const n = me.me?.displayName || me.me?.email || '?'
  return n.split(/[\s@.]+/).filter(Boolean).slice(0, 2).map(s => s[0]!.toUpperCase()).join('')
})

async function signOut() {
  try {
    await api.post('/auth/logout')
  } finally {
    me.me = null
    await navigateTo('/sign-in')
  }
}
</script>

<template>
  <header class="bg-card border-b border-line">
    <div class="max-w-[1200px] mx-auto h-16 px-4 sm:px-6 flex items-center gap-3 sm:gap-6">
      <NuxtLink to="/log" class="font-semibold whitespace-nowrap shrink-0">Work Ledger</NuxtLink>
      <SearchBox class="flex-1 min-w-0 max-w-[520px] mx-auto" />
      <DropdownMenuRoot>
        <DropdownMenuTrigger class="btn btn-secondary btn-icon shrink-0 rounded-full overflow-hidden">
          <img v-if="me.me?.avatarUrl" :src="me.me.avatarUrl" alt="" class="w-full h-full object-cover" referrerpolicy="no-referrer">
          <span v-else class="text-meta font-semibold" aria-hidden="true">{{ initials }}</span>
          <span class="sr-only">Account menu</span>
        </DropdownMenuTrigger>
        <DropdownMenuPortal>
          <DropdownMenuContent class="menu" align="end" :side-offset="6">
            <div class="px-3 py-2 meta truncate max-w-[240px]">{{ me.me?.email }}</div>
            <DropdownMenuSeparator class="h-px bg-line my-1" />
            <DropdownMenuItem class="menu-item" @select="navigateTo('/settings')">Settings</DropdownMenuItem>
            <DropdownMenuItem as="a" class="menu-item" :href="api.base + '/api/export.json'">Export as JSON</DropdownMenuItem>
            <DropdownMenuItem as="a" class="menu-item" :href="api.base + '/api/export.zip'">Export as CSV (ZIP)</DropdownMenuItem>
            <DropdownMenuSeparator class="h-px bg-line my-1" />
            <DropdownMenuItem class="menu-item" @select="signOut">Sign out</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenuPortal>
      </DropdownMenuRoot>
    </div>
  </header>
</template>
