<script setup lang="ts">
import { ComboboxAnchor, ComboboxContent, ComboboxEmpty, ComboboxGroup, ComboboxInput, ComboboxItem, ComboboxLabel, ComboboxPortal, ComboboxRoot, ComboboxViewport } from 'reka-ui'
import type { SearchResults } from '~/types'
import { searchGroups, type SearchGroup } from '~/utils/search'
import { formatDay } from '~/utils/dates'

const api = useApi()
const me = useMe()
const term = ref('')
const open = ref(false)
const groups = ref<SearchGroup[]>([])
const searched = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0

watch(term, (q) => {
  clearTimeout(timer)
  if (!q.trim()) {
    groups.value = []
    open.value = false
    return
  }
  timer = setTimeout(async () => {
    const mine = ++seq
    try {
      const r = await api.get<SearchResults>('/api/search', { q })
      if (mine !== seq) return
      groups.value = searchGroups(r, d => formatDay(d, me.today))
      searched.value = q
      open.value = true
    } catch { /* toast-free: search is best effort */ }
  }, 150)
})

function go(to: unknown) {
  if (typeof to !== 'string' || !to) return
  open.value = false
  term.value = ''
  ;(document.activeElement as HTMLElement | null)?.blur()
  navigateTo(to)
}
</script>

<template>
  <ComboboxRoot v-model:open="open" :model-value="''" ignore-filter :reset-search-term-on-blur="false" :reset-search-term-on-select="false" @update:model-value="go">
    <ComboboxAnchor class="relative block w-full">
      <svg class="absolute left-3 top-1/2 -translate-y-1/2 text-muted pointer-events-none" width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" stroke-width="1.6" /><path d="M11 11l3.5 3.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
      <ComboboxInput
        id="global-search" v-model="term" class="field pl-9" placeholder="Search" aria-label="Search everything"
        autocomplete="off" aria-keyshortcuts="/" @keydown.esc="open = false"
      />
      <kbd v-if="!term" class="kbd absolute right-2 top-1/2 -translate-y-1/2 pointer-events-none hidden lg:inline-flex" aria-hidden="true">/</kbd>
    </ComboboxAnchor>
    <ComboboxPortal>
      <ComboboxContent position="popper" :side-offset="6" class="menu w-[var(--reka-combobox-trigger-width)] min-w-[280px] max-w-[calc(100vw-16px)]" :style="{ maxHeight: 'min(70dvh, 520px)' }">
        <ComboboxViewport>
          <ComboboxGroup v-for="g in groups" :key="g.label" class="pb-1">
            <ComboboxLabel class="px-3 pt-2 pb-1 meta font-semibold">{{ g.label }}</ComboboxLabel>
            <ComboboxItem v-for="h in g.hits" :key="h.key" :value="h.to" class="menu-item flex-col !items-start !gap-0">
              <span class="line-clamp-1">{{ h.text }}</span>
              <span v-if="h.meta" class="meta line-clamp-1">{{ h.meta }}</span>
            </ComboboxItem>
          </ComboboxGroup>
          <ComboboxEmpty class="px-3 py-2 meta">No results</ComboboxEmpty>
          <ComboboxItem v-if="searched" :value="`/search?q=${encodeURIComponent(searched)}`" class="menu-item font-medium border-t border-line mt-1">
            See all results
          </ComboboxItem>
        </ComboboxViewport>
      </ComboboxContent>
    </ComboboxPortal>
  </ComboboxRoot>
</template>
