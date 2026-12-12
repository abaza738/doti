<script setup lang="ts">
import type { Entry, Person } from '~/types'
import type { ListState } from '~/stores/data'
import { addDays, formatDay } from '~/utils/dates'

const route = useRoute()
const router = useRouter()
const data = useData()
const me = useMe()
const api = useApi()
const people = data.list<Person>('people')
const tags = data.query<{ items: string[] }>('/api/tags', {}, ['entries', 'wins'])
const peopleById = computed(() => new Map(people.items.map(p => [p.id, p])))

const q = (k: string) => (typeof route.query[k] === 'string' ? (route.query[k] as string) : undefined)
const filters = computed(() => ({ from: q('from'), to: q('to'), tag: q('tag'), person: q('person') }))
const hasFilters = computed(() => Object.values(filters.value).some(Boolean))

function setFilter(key: string, value: string | undefined) {
  router.replace({ query: { ...route.query, [key]: value || undefined } })
}

// 30 days at a time. With a date range in the filters, that range instead.
const windows = ref(1)
const lists = computed<ListState<Entry>[]>(() => {
  const f = filters.value
  if (f.from || f.to) return [data.list<Entry>('entries', { ...f, status: 'done' })]
  return Array.from({ length: windows.value }, (_, i) => {
    const to = addDays(me.today, -30 * i)
    return data.list<Entry>('entries', { status: 'done', from: addDays(to, -29), to: i === 0 ? undefined : to, tag: f.tag, person: f.person })
  })
})
const entries = computed(() => lists.value.flatMap(l => l.items))
const first = computed(() => lists.value[0]!)
const allReady = computed(() => lists.value.every(l => l.status === 'ready'))
const oldestShown = computed(() => addDays(me.today, -30 * windows.value + 1))

const groups = computed(() => {
  const out: { date: string; entries: Entry[] }[] = []
  for (const e of entries.value) {
    const last = out[out.length - 1]
    if (last?.date === e.date) last.entries.push(e)
    else out.push({ date: e.date, entries: [e] })
  }
  return out
})

// A link to an older entry widens the window until it is in view.
const highlight = useHighlight(() => allReady.value)
watch(highlight, async (id) => {
  if (!id || hasFilters.value || entries.value.some(e => e.id === id)) return
  try {
    const e = await api.get<Entry>(`/api/entries/${id}`)
    if (e.status !== 'done') return void navigateTo(`/now?highlight=${id}`, { replace: true }) // reopened since
    const days = Math.ceil((Date.parse(me.today) - Date.parse(e.date)) / 86_400_000)
    windows.value = Math.max(windows.value, Math.floor(days / 30) + 1)
  } catch { /* gone */ }
}, { immediate: true })

const editOpen = ref(false)
const editId = ref<string | null>(null)
function edit(e: Entry) {
  editId.value = e.id
  editOpen.value = true
}
</script>

<template>
  <div>
    <h1 class="text-title font-semibold mb-3">Daily log</h1>
    <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_300px] items-start">
      <section class="min-w-0 flex flex-col gap-3" aria-label="Entries">
        <LogEntryForm autofocus />
        <LogStatsPanel class="lg:hidden" />

        <div class="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:items-end" role="group" aria-label="Filters">
          <div class="min-w-0 sm:w-[170px]">
            <label for="f-from" class="label">From</label>
            <input id="f-from" type="date" class="field" :value="filters.from" @change="setFilter('from', ($event.target as HTMLInputElement).value)">
          </div>
          <div class="min-w-0 sm:w-[170px]">
            <label for="f-to" class="label">To</label>
            <input id="f-to" type="date" class="field" :value="filters.to" @change="setFilter('to', ($event.target as HTMLInputElement).value)">
          </div>
          <div class="min-w-0 sm:w-[170px]">
            <label for="f-tag" class="label">Tag</label>
            <select id="f-tag" class="field" :value="filters.tag ?? ''" @change="setFilter('tag', ($event.target as HTMLSelectElement).value)">
              <option value="">All tags</option>
              <option v-for="t in tags.data?.items ?? []" :key="t" :value="t">{{ t }}</option>
            </select>
          </div>
          <div class="min-w-0 sm:w-[170px]">
            <label for="f-person" class="label">Person</label>
            <select id="f-person" class="field" :value="filters.person ?? ''" @change="setFilter('person', ($event.target as HTMLSelectElement).value)">
              <option value="">Everyone</option>
              <option v-for="p in people.items" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </div>
          <button v-if="hasFilters" class="btn btn-quiet" @click="router.replace({ query: {} })">Clear filters</button>
        </div>

        <div class="card px-3 py-1">
          <LoadState :state="first" :rows="6">
            <p v-if="!entries.length && allReady" class="py-8 text-center text-muted">
              {{ hasFilters ? 'No entries match these filters.' : 'Nothing logged yet. One line a day is enough.' }}
            </p>
            <section v-for="g in groups" :key="g.date" class="py-2 border-b border-line last:border-0">
              <h2 class="meta font-semibold pt-2">{{ formatDay(g.date, me.today) }}</h2>
              <TransitionGroup tag="ul" name="fade">
                <LogEntryRow v-for="e in g.entries" :key="data.rowKey(e.id)" :entry="e" :people="peopleById" @edit="edit(e)" />
              </TransitionGroup>
            </section>
            <div v-if="!filters.from && !filters.to" class="py-3 flex items-center justify-between gap-3 flex-wrap">
              <span class="meta">Showing since {{ formatDay(oldestShown, me.today) }}</span>
              <button class="btn btn-secondary" :disabled="!allReady" @click="windows++">Show 30 more days</button>
            </div>
          </LoadState>
        </div>
      </section>
      <LogStatsPanel class="hidden lg:block lg:sticky lg:top-4" />
    </div>
    <EntryDialog v-if="editId" :key="editId" v-model:open="editOpen" :entry-id="editId" />
  </div>
</template>
