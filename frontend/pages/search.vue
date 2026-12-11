<script setup lang="ts">
import type { SearchResults } from '~/types'
import { searchGroups } from '~/utils/search'
import { formatDay } from '~/utils/dates'

const route = useRoute()
const me = useMe()
const q = computed(() => String(route.query.q ?? ''))
const results = computed(() => useData().query<SearchResults>('/api/search', { q: q.value, all: '1' },
  ['log-entries', 'commitments', 'people', 'goals', 'wins']))
const groups = computed(() => results.value.data ? searchGroups(results.value.data, d => formatDay(d, me.today)) : [])
</script>

<template>
  <div class="max-w-[800px]">
    <h1 class="text-title font-semibold mb-6 break-words">Results for "{{ q }}"</h1>
    <LoadState :state="results">
      <p v-if="!groups.length" class="text-muted">Nothing matches. Try fewer or different words.</p>
      <section v-for="g in groups" :key="g.label" class="card px-4 sm:px-5 py-3 mb-4">
        <h2 class="text-section font-semibold py-1">{{ g.label }} <span class="meta font-normal">{{ g.hits.length }}</span></h2>
        <ul class="divide-y divide-line">
          <li v-for="h in g.hits" :key="h.key">
            <NuxtLink :to="h.to" class="block py-2 -mx-2 px-2 rounded-control hover:bg-[var(--hover)]">
              <span class="block break-words">{{ h.text }}</span>
              <span v-if="h.meta" class="meta">{{ h.meta }}</span>
            </NuxtLink>
          </li>
        </ul>
      </section>
    </LoadState>
  </div>
</template>
