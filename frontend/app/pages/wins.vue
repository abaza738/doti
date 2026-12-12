<script setup lang="ts">
import type { Goal, Win } from '~/types'
import { winSchema, check } from '~/utils/schemas'
import { groupWins, winsAsMarkdown, winsAsText } from '~/utils/copy'
import { addDays } from '~/utils/dates'

const route = useRoute()
const router = useRouter()
const data = useData()
const me = useMe()
const actions = useActions()
const goals = data.list<Goal>('goals')
const tags = data.query<{ items: string[] }>('/api/tags', {}, ['log-entries', 'wins'])

const q = (k: string) => (typeof route.query[k] === 'string' ? (route.query[k] as string) : undefined)
const presets = [
  { v: undefined, l: 'All time' }, { v: '3m', l: 'Last 3 months' }, { v: '6m', l: 'Last 6 months' },
  { v: 'year', l: 'This year' }, { v: 'custom', l: 'Custom' },
] as const
const range = computed(() => q('range'))
const params = computed(() => {
  const r = range.value
  let from: string | undefined, to: string | undefined
  if (r === '3m') from = addDays(me.today, -91)
  else if (r === '6m') from = addDays(me.today, -182)
  else if (r === 'year') from = me.today.slice(0, 4) + '-01-01'
  else if (r === 'custom') { from = q('from'); to = q('to') }
  return { from, to, goal: q('goal'), tag: q('tag') }
})
const setQuery = (patch: Record<string, string | undefined>) => router.replace({ query: { ...route.query, ...patch } })
const wins = computed(() => data.list<Win>('wins', params.value))
const groups = computed(() => groupWins(wins.value.items, goals.items))
const activeGoals = computed(() => goals.items)
useHighlight(() => wins.value.status === 'ready')

// add form
const form = reactive({ text: '', impact: '', goalId: '', date: me.today, tags: [] as string[] })
watch(() => me.today, (d, before) => { if (form.date === before) form.date = d }) // left open overnight
const errors = ref<Record<string, string>>({})
const textInput = ref<HTMLInputElement>()
const tagInput = ref<{ commit: () => void }>()
async function add() {
  tagInput.value?.commit()
  const r = check(winSchema, form)
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  errors.value = {}
  Object.assign(form, { text: '', impact: '', tags: [] })
  textInput.value?.focus()
  await actions.createWin(r.data).catch(() => {})
}

const asText = () => winsAsText(wins.value.items, goals.items)
function download() {
  const blob = new Blob([winsAsMarkdown(wins.value.items, goals.items)], { type: 'text/markdown' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = `review-evidence-${me.today}.md`
  a.click()
  URL.revokeObjectURL(a.href)
}
</script>

<template>
  <div>
    <h1 class="text-title font-semibold mb-3">Review evidence</h1>
    <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_300px] items-start">
      <section class="min-w-0 flex flex-col gap-3" aria-label="Wins">
        <form class="card p-3 flex flex-col gap-2" novalidate @submit.prevent="add">
          <div>
            <label for="win-text" class="sr-only">Win</label>
            <input id="win-text" ref="textInput" v-model="form.text" class="field" placeholder="What did you achieve?" maxlength="1000" data-shortcut="new" autocomplete="off" :aria-invalid="!!errors.text">
            <p v-if="errors.text" class="field-error">{{ errors.text }}</p>
          </div>
          <input v-model="form.impact" class="field" placeholder="Cut p95 latency from 800ms to 200ms" maxlength="1000" aria-label="Impact">
          <div class="grid gap-2 sm:grid-cols-[1fr_170px_1fr_auto]">
            <select v-model="form.goalId" class="field" aria-label="Goal">
              <option value="">No goal</option>
              <option v-for="g in activeGoals" :key="g.id" :value="g.id">{{ g.title }}</option>
            </select>
            <input v-model="form.date" type="date" class="field" aria-label="Date">
            <TagInput ref="tagInput" v-model="form.tags" />
            <button type="submit" class="btn btn-primary">Add</button>
          </div>
        </form>

        <div class="flex flex-col gap-2" role="group" aria-label="Filters">
          <div class="seg self-start max-w-full overflow-x-auto">
            <button v-for="p in presets" :key="p.l" type="button" class="shrink-0" :aria-pressed="range === p.v" @click="setQuery({ range: p.v, from: undefined, to: undefined })">{{ p.l }}</button>
          </div>
          <div class="flex flex-wrap gap-2 items-end">
            <template v-if="range === 'custom'">
              <input type="date" class="field !w-[170px]" aria-label="From" :value="q('from')" @change="setQuery({ from: ($event.target as HTMLInputElement).value || undefined })">
              <input type="date" class="field !w-[170px]" aria-label="To" :value="q('to')" @change="setQuery({ to: ($event.target as HTMLInputElement).value || undefined })">
            </template>
            <select class="field !w-[180px]" aria-label="Goal" :value="q('goal') ?? ''" @change="setQuery({ goal: ($event.target as HTMLSelectElement).value || undefined })">
              <option value="">All goals</option>
              <option value="none">Not linked to a goal</option>
              <option v-for="g in goals.items" :key="g.id" :value="g.id">{{ g.title }}</option>
            </select>
            <select class="field !w-[170px]" aria-label="Tag" :value="q('tag') ?? ''" @change="setQuery({ tag: ($event.target as HTMLSelectElement).value || undefined })">
              <option value="">All tags</option>
              <option v-for="t in tags.data?.items ?? []" :key="t" :value="t">{{ t }}</option>
            </select>
          </div>
        </div>

        <LoadState :state="wins">
          <p v-if="!wins.items.length" class="card py-8 text-center text-muted">No wins here yet. Save one from the log, or add it above.</p>
          <section v-for="g in groups" :key="g.id ?? 'none'" class="card px-3 py-2">
            <h2 class="text-section font-semibold py-1">{{ g.title }} <span class="meta font-normal">{{ g.wins.length }}</span></h2>
            <TransitionGroup tag="ul" name="fade" class="divide-y divide-line">
              <WinRow v-for="w in g.wins" :key="data.rowKey(w.id)" :win="w" :goals="goals.items" />
            </TransitionGroup>
          </section>
        </LoadState>
      </section>

      <aside class="card p-3 lg:sticky lg:top-4 flex flex-col gap-3" aria-label="Export">
        <div>
          <div class="text-title font-semibold text-accent">{{ wins.items.length }}</div>
          <div class="meta">{{ wins.items.length === 1 ? 'win' : 'wins' }} in this view</div>
        </div>
        <CopyButton :text="asText" variant="primary" />
        <button class="btn btn-secondary" @click="download">Download as Markdown</button>
      </aside>
    </div>
  </div>
</template>
