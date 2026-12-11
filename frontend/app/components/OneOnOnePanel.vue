<script setup lang="ts">
import type { OneOnOne } from '~/types'
import { formatDay, isOverdue, dueLabel } from '~/utils/dates'
import { oneOnOneText } from '~/utils/copy'

const props = defineProps<{ personId: string }>()
const open = defineModel<boolean>('open', { required: true })
const me = useMe()
const prep = useData().query<OneOnOne>(`/api/people/${props.personId}/one-on-one`, {}, ['commitments', 'log-entries', 'people'])
const text = () => {
  const d = prep.data!
  return oneOnOneText({ name: d.person.name, date: d.today, iOwe: d.iOwe, theyOwe: d.theyOwe, entries: d.logEntries })
}
</script>

<template>
  <AppDialog v-model:open="open" :title="`Prepare for 1:1 with ${prep.data?.person.name ?? ''}`" wide>
    <LoadState :state="prep">
      <template v-if="prep.data">
        <section v-for="s in [{ t: 'I owe', items: prep.data.iOwe }, { t: `Waiting on ${prep.data.person.name}`, items: prep.data.theyOwe }]" :key="s.t" class="mb-4">
          <h3 class="font-semibold mb-1">{{ s.t }}</h3>
          <p v-if="!s.items.length" class="text-muted">Nothing open.</p>
          <ul class="flex flex-col gap-1">
            <li v-for="c in s.items" :key="c.id" class="flex flex-wrap gap-x-2">
              <span>{{ c.text }}</span>
              <span v-if="c.dueDate" class="meta" :class="isOverdue(c.dueDate, me.today) && 'overdue'">{{ dueLabel(c.dueDate, me.today) }}</span>
            </li>
          </ul>
        </section>
        <section class="mb-4">
          <h3 class="font-semibold mb-1">Recent work together</h3>
          <p class="meta mb-1">
            {{ prep.data.lastOneOnOne ? `Since your last 1:1 on ${formatDay(prep.data.lastOneOnOne, me.today)}` : 'Last 30 days' }}
          </p>
          <p v-if="!prep.data.logEntries.length" class="text-muted">No log entries with them.</p>
          <ul class="flex flex-col gap-1">
            <li v-for="e in prep.data.logEntries" :key="e.id"><span class="meta mr-2">{{ formatDay(e.date, me.today) }}</span>{{ e.text }}</li>
          </ul>
        </section>
        <div class="flex justify-end gap-2 flex-wrap">
          <button class="btn btn-secondary" @click="open = false">Close</button>
          <CopyButton :text="text" variant="primary" />
        </div>
      </template>
    </LoadState>
  </AppDialog>
</template>
