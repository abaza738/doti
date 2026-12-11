<script setup lang="ts">
// "I owe" and "Waiting on them", with Open / Done / All.
import type { Commitment } from '~/types'

const props = defineProps<{ person?: string; status: 'open' | 'closed' | 'all' }>()
const data = useData()
const list = computed(() =>
  data.list<Commitment>('commitments', { status: props.status, person: props.person }, { all: props.status === 'open' }))
const iOwe = computed(() => list.value.items.filter(c => c.direction === 'i_owe'))
const theyOwe = computed(() => list.value.items.filter(c => c.direction === 'they_owe'))
const empty = { open: 'Nothing open.', closed: 'Nothing done yet.', all: 'Nothing here yet.' }
</script>

<template>
  <LoadState :state="list">
    <section v-for="s in [{ title: 'I owe', items: iOwe }, { title: 'Waiting on them', items: theyOwe }]" :key="s.title" class="mb-3 last:mb-0">
      <h2 class="text-section font-semibold mb-1">{{ s.title }} <span class="meta font-normal">{{ s.items.length }}</span></h2>
      <p v-if="!s.items.length" class="text-muted py-2">{{ empty[status] }}</p>
      <TransitionGroup tag="ul" name="fade">
        <CommitmentRow v-for="c in s.items" :key="data.rowKey(c.id)" :c="c" :show-person="!person" />
      </TransitionGroup>
    </section>
    <button v-if="list.nextCursor" class="btn btn-secondary mt-2" :disabled="list.loadingMore" @click="data.loadMore(list)">Show more</button>
  </LoadState>
</template>
