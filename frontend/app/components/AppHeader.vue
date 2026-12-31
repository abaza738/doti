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
    location.assign('/sign-in')
  } catch (e) {
    useToasts().error(e instanceof ApiFailure ? e.message : 'Could not sign out.')
  }
}
</script>

<template>
  <header class="chrome">
    <!-- One bar on wide screens; tabs drop to their own row below lg. -->
    <div class="max-w-[1200px] mx-auto px-3 sm:px-4 flex flex-wrap items-center gap-x-3 lg:gap-x-4 lg:h-12">
      <NuxtLink to="/now" class="font-display font-semibold whitespace-nowrap shrink-0 h-12 lg:h-auto flex items-center gap-2"><AppMark />doti</NuxtLink>
      <TabBar class="order-last w-full -mx-2.5 lg:order-none lg:w-auto lg:mx-0 lg:flex-1 min-w-0" />
      <SearchBox class="flex-1 min-w-0 lg:flex-none lg:w-[260px]" />
      <DropdownMenuRoot>
        <DropdownMenuTrigger class="btn btn-secondary btn-icon shrink-0 rounded-full overflow-hidden">
          <img v-if="me.me?.avatarUrl" :src="me.me.avatarUrl" alt="" class="w-full h-full object-cover" referrerpolicy="no-referrer">
          <span v-else class="text-meta font-semibold" aria-hidden="true">{{ initials }}</span>
          <span class="sr-only">Account menu</span>
        </DropdownMenuTrigger>
        <DropdownMenuPortal>
          <DropdownMenuContent class="menu" align="end" :side-offset="6">
            <div class="px-2 py-1.5 meta truncate max-w-[240px]">{{ me.me?.email }}</div>
            <DropdownMenuSeparator class="h-px bg-line my-1" />
            <DropdownMenuItem v-if="me.me?.isAdmin" class="menu-item" @select="navigateTo('/admin')">Admin</DropdownMenuItem>
            <DropdownMenuItem class="menu-item" @select="navigateTo('/settings')">Settings <kbd class="kbd ml-auto">g s</kbd></DropdownMenuItem>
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
