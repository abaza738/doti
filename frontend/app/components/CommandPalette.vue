<script setup lang="ts">
// Ctrl+K: commands, then search results for the same text.
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import type { NowData, SearchResults } from '~/types'
import { searchGroups } from '~/utils/search'
import { formatDay } from '~/utils/dates'

const open = defineModel<boolean>('open', { required: true })
const api = useApi()
const me = useMe()
const uid = useId()

interface Item { key: string; label: string; meta?: string; keys?: string; run: () => void }
interface Group { label: string; items: Item[] }

const actions = useActions()
const go = (to: string) => () => navigateTo(to)
async function startNext() {
  const found = await api.get<NowData>('/api/now').catch(() => null)
  if (!found) return void useToasts().error("Can't reach the server.")
  const next = found.queue[0]
  if (next) actions.transitionEntry(next.id, 'active').catch(() => {})
  else useToasts().info('Nothing in the queue.')
}
const goNew = (to: string) => async () => {
  await navigateTo(to)
  focusNew()
}
const commands: Item[] = [
  { key: 'now', label: 'Go to Now', keys: '1', run: go('/now') },
  { key: 'focus', label: 'Open Focus', keys: 'g f', run: openFocus },
  { key: 'log', label: 'Go to Daily log', keys: '2', run: go('/log') },
  { key: 'people', label: 'Go to People', keys: '3', run: go('/people') },
  { key: 'goals', label: 'Go to Goals', keys: '4', run: go('/goals') },
  { key: 'wins', label: 'Go to Review evidence', keys: '5', run: go('/wins') },
  { key: 'review', label: 'Go to Weekly review', keys: '6', run: go('/review') },
  { key: 'new-task', label: 'Add for later today', run: goNew('/now') },
  { key: 'clock-in', label: 'Clock in', run: () => { actions.clockIn().catch(() => {}) } },
  { key: 'clock-out', label: 'Clock out', run: () => { actions.clockOut().catch(() => {}) } },
  { key: 'start-next', label: 'Start next task', run: startNext },
  { key: 'settings', label: 'Go to Settings', keys: 'g s', run: go('/settings') },
  { key: 'new-log', label: 'New log entry', keys: 'c', run: quickLog },
  { key: 'new-commitment', label: 'New commitment', run: goNew('/people') },
  { key: 'new-goal', label: 'New goal', run: goNew('/goals') },
  { key: 'new-win', label: 'New win', run: goNew('/wins') },
  { key: 'new-person', label: 'Add person', run: () => { overlays.addPerson.value = true } },
  { key: 'theme', label: 'Switch light or dark theme', keys: 't', run: toggleTheme },
  { key: 'export-json', label: 'Export as JSON', run: () => location.assign(api.base + '/api/export.json') },
  { key: 'export-zip', label: 'Export as CSV (ZIP)', run: () => location.assign(api.base + '/api/export.zip') },
  { key: 'help', label: 'Keyboard shortcuts', keys: '?', run: () => { overlays.help.value = true } },
]

const term = ref('')
const hits = ref<Group[]>([])
const active = ref(0)
let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0

watch(open, (v) => {
  if (!v) return
  term.value = ''
  active.value = 0
})
watch(term, (q) => {
  active.value = 0
  clearTimeout(timer)
  if (q.trim().length < 2) {
    hits.value = []
    return
  }
  timer = setTimeout(async () => {
    const mine = ++seq
    try {
      const r = await api.get<SearchResults>('/api/search', { q })
      if (mine !== seq) return
      hits.value = searchGroups(r, d => formatDay(d, me.today)).map(g => ({
        label: g.label,
        items: g.hits.map(h => ({ key: h.key, label: h.text, meta: h.meta, run: go(h.to) })),
      }))
      hits.value.push({ label: '', items: [{ key: 'all', label: `See all results for "${q}"`, run: go(`/search?q=${encodeURIComponent(q)}`) }] })
    } catch { /* search is best effort */ }
  }, 150)
})

const groups = computed<Group[]>(() => {
  const words = term.value.toLowerCase().split(/\s+/).filter(Boolean)
  const cmds = commands.filter(c => words.every(w => c.label.toLowerCase().includes(w)))
  return [{ label: 'Commands', items: cmds }, ...hits.value].filter(g => g.items.length)
})
const flat = computed(() => groups.value.flatMap(g => g.items))
const optionId = (i: number) => `${uid}-opt-${i}`
const indexOf = (it: Item) => flat.value.indexOf(it)

// Run the command once the dialog has closed, so its focus restore does not undo ours.
let pending: Item | null = null
function choose(it: Item | undefined) {
  if (!it) return
  pending = it
  open.value = false
}
function onCloseAutoFocus(e: Event) {
  if (!pending) return
  e.preventDefault()
  const it = pending
  pending = null
  it.run()
}

function onKey(e: KeyboardEvent) {
  const n = flat.value.length
  if (!n) return
  if (e.key === 'ArrowDown' || (e.ctrlKey && e.key === 'n')) active.value = (active.value + 1) % n
  else if (e.key === 'ArrowUp' || (e.ctrlKey && e.key === 'p')) active.value = (active.value - 1 + n) % n
  else if (e.key === 'Enter') choose(flat.value[active.value])
  else return
  e.preventDefault()
  nextTick(() => document.getElementById(optionId(active.value))?.scrollIntoView({ block: 'nearest' }))
}
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-40 bg-black/40" />
      <DialogContent
        class="palette outline-none fixed z-50 left-1/2 top-[12vh] -translate-x-1/2 w-[calc(100vw-24px)] max-w-[560px] bg-card rounded-card overflow-hidden"
        :style="{ boxShadow: 'var(--shadow-float)' }"
        :aria-describedby="undefined"
        @close-auto-focus="onCloseAutoFocus"
      >
        <DialogTitle class="sr-only">Command palette</DialogTitle>
        <input
          v-model="term"
          class="w-full h-11 px-4 bg-transparent border-b border-line outline-none text-body"
          placeholder="Type a command or search"
          role="combobox" aria-expanded="true" aria-autocomplete="list" :aria-controls="`${uid}-list`"
          :aria-activedescendant="flat.length ? optionId(active) : undefined"
          autocomplete="off" spellcheck="false"
          @keydown="onKey"
        >
        <div :id="`${uid}-list`" role="listbox" aria-label="Commands and results" class="max-h-[min(60dvh,420px)] overflow-y-auto p-1">
          <div v-for="g in groups" :key="g.label" role="group" :aria-label="g.label || undefined">
            <div v-if="g.label" class="px-2 pt-2 pb-1 meta font-semibold" aria-hidden="true">{{ g.label }}</div>
            <div
              v-for="it in g.items" :id="optionId(indexOf(it))" :key="it.key"
              role="option" :aria-selected="indexOf(it) === active"
              class="menu-item" :data-highlighted="indexOf(it) === active ? '' : undefined"
              @pointermove="active = indexOf(it)" @click="choose(it)"
            >
              <span class="min-w-0 flex-1">
                <span class="block truncate">{{ it.label }}</span>
                <span v-if="it.meta" class="block meta truncate">{{ it.meta }}</span>
              </span>
              <kbd v-if="it.keys" class="kbd">{{ it.keys }}</kbd>
            </div>
          </div>
          <p v-if="!flat.length" class="px-2 py-2 meta">No matches</p>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.palette[data-state='open'] { animation: palette-in var(--t-dialog-in) var(--ease-out); }
@keyframes palette-in { from { opacity: 0; transform: translate(-50%, -4px) scale(0.98); } }
@media (prefers-reduced-motion: reduce) {
  .palette[data-state='open'] { animation: none; }
}
</style>
