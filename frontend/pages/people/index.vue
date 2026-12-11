<script setup lang="ts">
import type { Person } from '~/types'

const route = useRoute()
const router = useRouter()
const data = useData()
const people = data.list<Person>('people')
const showArchived = ref(false)
const addOpen = ref(false)

const status = computed(() => (['open', 'closed', 'all'].includes(String(route.query.status)) ? String(route.query.status) : 'open') as 'open' | 'closed' | 'all')
const visible = computed(() => people.items.filter(p => p.archived === showArchived.value))
const options = [{ v: 'open', l: 'Open' }, { v: 'closed', l: 'Done' }, { v: 'all', l: 'All' }] as const

function setStatus(v: string) {
  router.replace({ query: { ...route.query, status: v === 'open' ? undefined : v } })
}
const commitments = computed(() => data.list('commitments', { status: status.value }, { all: status.value === 'open' }))
useHighlight(() => commitments.value.status === 'ready')
</script>

<template>
  <div>
    <h1 class="text-title font-semibold mb-6">People</h1>
    <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px] items-start">
      <section class="min-w-0 flex flex-col gap-4" aria-label="Commitments">
        <div class="card p-4">
          <CommitmentForm />
        </div>
        <div class="card p-4 sm:p-5">
          <div class="flex justify-end mb-2">
            <div class="seg" role="group" aria-label="Show">
              <button v-for="o in options" :key="o.v" type="button" :aria-pressed="status === o.v" @click="setStatus(o.v)">{{ o.l }}</button>
            </div>
          </div>
          <CommitmentSections :status="status" />
        </div>
      </section>

      <aside class="card p-2" aria-label="People">
        <LoadState :state="people">
          <ul>
            <li>
              <span class="flex items-center justify-between min-h-11 px-3 rounded-control bg-[var(--hover)] font-medium" aria-current="page">Everyone</span>
            </li>
            <li v-for="p in visible" :key="p.id">
              <NuxtLink :to="`/people/${p.id}`" class="flex items-center justify-between gap-3 min-h-11 px-3 rounded-control hover:bg-[var(--hover)]">
                <span class="truncate">{{ p.name }}</span>
                <span v-if="p.openIOwe || p.openTheyOwe" class="meta whitespace-nowrap">{{ p.openIOwe }} owed · {{ p.openTheyOwe }} waiting</span>
              </NuxtLink>
            </li>
          </ul>
          <p v-if="!visible.length" class="px-3 py-3 text-muted">{{ showArchived ? 'No archived people.' : 'No people yet.' }}</p>
          <div class="flex items-center justify-between gap-2 border-t border-line mt-2 pt-2 px-1">
            <button class="btn btn-secondary" @click="addOpen = true">Add person</button>
            <button class="btn btn-quiet" :aria-pressed="showArchived" @click="showArchived = !showArchived">
              {{ showArchived ? 'Hide archived' : 'Show archived' }}
            </button>
          </div>
        </LoadState>
      </aside>
    </div>
    <PersonDialog v-model:open="addOpen" />
  </div>
</template>
