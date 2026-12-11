<script setup lang="ts">
import type { LogStats } from '~/types'
import { formatDay } from '~/utils/dates'

const stats = useData().query<LogStats>('/api/stats/log', {}, ['log-entries'])
const me = useMe()
const level = (n: number) => (n === 0 ? 0 : n === 1 ? 1 : n <= 3 ? 2 : 3)
</script>

<template>
  <aside class="card p-3" aria-label="Log stats">
    <LoadState :state="stats" :rows="2">
      <div v-if="stats.data" class="flex flex-wrap gap-x-6 gap-y-3 lg:flex-col">
        <div class="flex gap-8">
          <div>
            <div class="text-title font-semibold text-accent">{{ stats.data.last7Days }}</div>
            <div class="meta">entries in the last 7 days</div>
          </div>
          <div>
            <div class="text-title font-semibold">{{ stats.data.streak }}</div>
            <div class="meta">workday streak</div>
          </div>
        </div>
        <div>
          <div
            class="grid grid-rows-7 grid-flow-col gap-[3px] w-max"
            role="img" :aria-label="`Entries per day over the last 12 weeks, ${stats.data.heatmap.reduce((s, d) => s + d.count, 0)} in total`"
          >
            <span
              v-for="d in stats.data.heatmap" :key="d.date" class="w-[11px] h-[11px] rounded-[2px]"
              :style="{ background: `var(--heat-${level(d.count)})` }"
              :title="`${formatDay(d.date, me.today)}: ${d.count} ${d.count === 1 ? 'entry' : 'entries'}`"
            />
          </div>
          <div class="meta mt-2">Last 12 weeks</div>
        </div>
      </div>
      <p class="meta mt-3 pt-3 border-t border-line">Log right after a meeting or a merged PR, not at the end of the day.</p>
    </LoadState>
  </aside>
</template>
