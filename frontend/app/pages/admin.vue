<script setup lang="ts">
import type { AdminStats } from '~/types'
import { formatDay } from '~/utils/dates'

// The API decides who gets the numbers; this only keeps others off an empty page.
definePageMeta({
  middleware: () => {
    const { me } = useMe()
    if (me && !me.isAdmin) return abortNavigation({ statusCode: 404, statusMessage: 'Page not found' })
  },
})

const me = useMe()
const data = useData()
const stats = data.query<AdminStats>('/api/admin/stats')
if (stats.data) data.retry(stats) // opened before: show that, then the numbers of now
const s = computed(() => stats.data)

type Figure = 'active' | 'daysUsed' | 'new' | 'total'
const picked = ref<Figure>('active')
const figures = computed(() => {
  const { people: p, daily } = s.value!
  const before = (text: string, n: number) => (daily ? text : `${text}, ${n} before`)
  return [
    { key: 'active', label: 'Active', value: p.active, note: before('last 7 days', p.activeBefore) },
    { key: 'daysUsed', label: 'Days used per week', value: p.daysUsed, note: before('per active person', p.daysUsedBefore) },
    { key: 'new', label: 'New', value: p.new, note: before('last 7 days', p.newBefore) },
    { key: 'total', label: 'Users', value: p.total, note: 'in total' },
  ] as const
})

const short = (day: string) => formatDay(day, me.today).replace(/^\w+, /, '')
const chart = computed(() => {
  const values = s.value!.periods.map(p => p[picked.value])
  const top = Math.max(4, Math.ceil(Math.max(0, ...values) / 4) * 4)
  return {
    top,
    label: `${figures.value.find(f => f.key === picked.value)!.label} per ${s.value!.daily ? 'day' : 'week'}: ${values.join(', ')}`,
    bars: s.value!.periods.map((p, i) => ({
      ...p, value: values[i]!, height: `${(values[i]! / top) * 100}%`,
      when: p.from === p.to ? short(p.to) : `${short(p.from)} to ${short(p.to)}`,
    })),
  }
})

const share = (n: number, of: number) => (of ? Math.round((n / of) * 100) : 0)
const steps = computed(() => {
  const x = s.value!.started
  return [
    { label: 'Signed up', count: x.signedUp, of: x.signedUp },
    { label: 'Finished a task', count: x.finishedTask, of: x.signedUp },
    { label: 'Came back in week 2', ...x.week2 },
    { label: 'Still active after 4 weeks', ...x.week4 },
  ].filter((step, i) => i < 2 || step.of) // nobody has been here that long yet
})

const names: Record<AdminStats['features'][number]['key'], string> = {
  tasks: 'Tasks finished', log: 'Log entries', time: 'Time tracked', clock: 'Clock-ins', commitments: 'Commitments',
  goals: 'Goals and check-ins', wins: 'Review evidence', reviews: 'Weekly reviews',
}
const amount = (key: string, n: number | null) =>
  n === null ? 'Under 3 people' : n.toLocaleString('en-US') + (key === 'time' ? 'h' : '')
function change(f: AdminStats['features'][number]) {
  if (f.last7 === null || f.before7 === null) return ''
  const d = f.last7 - f.before7
  return (d > 0 ? '+' : d < 0 ? '−' : '±') + Math.abs(d)
}

const follow = computed(() => [
  { label: 'Planned tasks finished', percent: s.value!.followThrough.tasks },
  { label: 'Commitments kept on time', percent: s.value!.followThrough.commitments },
].filter(f => f.percent !== null))

const health = computed(() => {
  const h = s.value!.health
  const hours = h.lastBackupAt ? Math.max(0, Math.floor((stats.at - Date.parse(h.lastBackupAt)) / 3_600_000)) : null
  return [
    { label: 'Server errors, last 7 days', value: h.errors, warn: h.errors > 0 },
    { label: 'Clocked in for over 16 hours', value: `${h.stuckClocks} ${h.stuckClocks === 1 ? 'person' : 'people'}`, warn: h.stuckClocks > 0 },
    { label: 'Last backup', value: hours === null ? 'None yet' : hours < 48 ? `${hours}h ago` : `${Math.floor(hours / 24)} days ago`, warn: hours === null || hours > 26 },
    { label: 'Database size', value: `${(h.databaseBytes / 1_048_576).toFixed(1)} MB`, warn: false },
    { label: 'Open right now', value: h.openNow, warn: false },
  ]
})
</script>

<template>
  <div>
    <h1 class="text-title font-semibold mb-4">Admin</h1>
    <LoadState :state="stats" :rows="6">
      <div v-if="s" class="grid gap-4 lg:grid-cols-3">
        <section class="card p-4 lg:col-span-2" aria-label="People">
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-x-2 border-b border-line -mt-1">
            <button v-for="f in figures" :key="f.key" class="fig" :aria-pressed="picked === f.key" @click="picked = f.key">
              <span class="font-medium" :class="{ 'text-muted': picked !== f.key }">{{ f.label }}</span>
              <span class="text-title font-display font-semibold">{{ f.value }}</span>
              <span class="meta">{{ f.note }}</span>
            </button>
          </div>
          <div class="plot" role="img" :aria-label="chart.label">
            <div v-for="f in [0, 0.5, 1]" :key="f" class="gridline" :style="{ bottom: `${f * 100}%` }"><span class="meta">{{ chart.top * f }}</span></div>
            <div v-for="(b, i) in chart.bars" :key="b.to" class="bar" :class="{ 'is-late': i >= chart.bars.length / 2 }">
              <span class="fill" :style="{ height: b.height }" />
              <span v-if="i === chart.bars.length - 1" class="absolute font-semibold pb-0.5" :style="{ bottom: b.height }">{{ b.value }}</span>
              <span class="tip">
                <span class="font-semibold">{{ b.when }}</span>
                <span class="meta">{{ b.active }} active, {{ b.daysUsed }} days a week</span>
                <span class="meta">{{ b.new }} new, {{ b.total }} in total</span>
              </span>
            </div>
          </div>
          <div class="flex pl-7 pt-1.5 meta" aria-hidden="true">
            <span v-for="(b, i) in chart.bars" :key="b.to" class="flex-1 w-0 flex justify-center whitespace-nowrap" :class="{ 'max-sm:invisible': (chart.bars.length - 1 - i) % 3 }">{{ short(b.to) }}</span>
          </div>
        </section>

        <section class="card p-4 flex flex-col">
          <h2 class="text-section font-semibold">Getting started</h2>
          <div v-for="step in steps" :key="step.label" class="mt-3.5 lg:flex-1 lg:max-h-16">
            <div class="line"><span>{{ step.label }}</span><b>{{ step.count }}<template v-if="step.label !== 'Signed up'"> of {{ step.of }}</template></b></div>
            <div class="track"><span :style="{ width: `${share(step.count, step.of)}%` }" /></div>
          </div>
          <div v-if="!s.daily" class="line mt-3.5 pt-3 border-t border-line">
            <span>Went quiet, nothing for 14 days</span><b>{{ s.started.quiet.count }} of {{ s.started.quiet.of }}</b>
          </div>
        </section>

        <section class="card p-4 lg:col-span-2">
          <h2 class="text-section font-semibold">Features</h2>
          <table class="w-full mt-2">
            <thead>
              <tr class="meta">
                <th scope="col">Feature</th>
                <td class="bars" />
                <th scope="col"><span class="key-dot tried" />Tried it</th>
                <th v-if="!s.daily" scope="col"><span class="key-dot" />Still using it</th>
                <th scope="col">Last 7 days</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in s.features" :key="f.key">
                <th scope="row">{{ names[f.key] }}</th>
                <td class="bars">
                  <div class="track two">
                    <span class="tried" :style="{ width: `${share(f.tried, s.people.total)}%` }" />
                    <span v-if="!s.daily" :style="{ width: `${share(f.still, s.people.total)}%` }" />
                  </div>
                </td>
                <td>{{ f.tried }}</td>
                <td v-if="!s.daily">{{ f.still }}<div v-if="f.window !== 7" class="meta">in {{ f.window }} days</div></td>
                <td :class="{ 'text-muted': f.last7 === null }">{{ amount(f.key, f.last7) }}<span v-if="!s.daily" class="meta inline-block min-w-[5ch] pl-1">{{ change(f) }}</span></td>
              </tr>
            </tbody>
          </table>
        </section>

        <div class="grid gap-4 content-start">
          <section class="card p-4">
            <h2 class="text-section font-semibold">Follow-through</h2>
            <div v-for="f in follow" :key="f.label" class="mt-3.5">
              <div class="line"><span>{{ f.label }}</span><b>{{ f.percent }}%</b></div>
              <div class="track"><span :style="{ width: `${f.percent}%` }" /></div>
            </div>
            <p v-if="!follow.length" class="meta mt-3.5">Shows once 3 people have planned tasks or commitments.</p>
          </section>
          <section class="card p-4">
            <h2 class="text-section font-semibold">Health</h2>
            <div v-for="h in health" :key="h.label" class="line mt-3.5"><span>{{ h.label }}</span><b :class="{ overdue: h.warn }">{{ h.value }}</b></div>
          </section>
        </div>
      </div>
    </LoadState>
  </div>
</template>

<style scoped>
.line { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; }
.line b { font-weight: 600; white-space: nowrap; }

/* A figure picks what the chart below shows. */
.fig {
  position: relative; display: flex; flex-direction: column; align-items: flex-start; text-align: left;
  padding: 8px 10px 12px; border-radius: var(--r-control) var(--r-control) 0 0; transition: background-color var(--t-fast);
}
.fig[aria-pressed='true']::after { content: ''; position: absolute; inset: auto 10px -1px; height: 2px; border-radius: 2px; background: var(--accent); }

.plot { position: relative; display: flex; height: 190px; margin-top: 26px; padding-left: 28px; }
.gridline { position: absolute; inset-inline: 0; border-top: 1px solid var(--line); }
.gridline span { position: absolute; left: 0; bottom: 1px; }
.bar { position: relative; flex: 1; display: flex; align-items: flex-end; justify-content: center; }
.fill { width: min(24px, 64%); background: var(--bead); border-radius: 4px 4px 0 0; }
.tip {
  position: absolute; z-index: 10; bottom: 40%; left: 50%; display: flex; flex-direction: column; padding: 6px 9px; white-space: nowrap;
  background: var(--card); border-radius: var(--r-control); box-shadow: var(--shadow-float);
  opacity: 0; pointer-events: none; transition: opacity var(--t-fast);
}
.bar.is-late .tip { left: auto; right: 50%; }
.bar:hover .tip { opacity: 1; }

.track { height: 8px; margin-top: 5px; border-radius: 4px; background: var(--wash); overflow: hidden; }
.track span { display: block; height: 100%; border-radius: 4px; background: var(--bead); }
.track.two { position: relative; margin: 0; }
.track.two span { position: absolute; inset: 0 auto 0 0; }
.track .tried, .key-dot.tried { background: var(--heat-1); }
.key-dot { display: inline-block; width: 8px; height: 8px; margin-right: 5px; border-radius: 2px; background: var(--bead); }

th, td { padding: 9px 8px; text-align: right; font-weight: 400; white-space: nowrap; }
th { font-weight: 500; }
th:first-child { padding-left: 0; text-align: left; }
th:last-child, td:last-child { padding-right: 0; }
tbody tr { border-top: 1px solid var(--line); }
.bars { width: 26%; }

@media (hover: hover) and (pointer: fine) { .fig:hover { background: var(--hover); } }
@media (max-width: 639px) {
  .bars, .key-dot { display: none; }
  th, td { padding-inline: 4px; }
  tbody th, tbody td { white-space: normal; }
}
</style>
