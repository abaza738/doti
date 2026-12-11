<script setup lang="ts">
// Skeleton rows while loading; after 10 seconds a note with Retry; an error
// message with Retry if loading failed. The default slot shows once ready.
import type { ListState, QueryState } from '~/stores/data'

const props = withDefaults(defineProps<{ state: ListState | QueryState; rows?: number }>(), { rows: 4 })
const data = useData()
</script>

<template>
  <div v-if="props.state.status === 'loading'" aria-busy="true">
    <span class="sr-only">Loading</span>
    <div v-for="i in rows" :key="i" class="py-3 flex flex-col gap-2">
      <div class="skeleton h-4" :style="{ width: `${85 - (i * 13) % 40}%` }" />
      <div class="skeleton h-3 w-24" />
    </div>
    <p v-if="props.state.slow" class="mt-2 flex items-center gap-3 flex-wrap">
      Still loading. Check your connection.
      <button class="btn btn-secondary" @click="data.retry(props.state)">Retry</button>
    </p>
  </div>
  <div v-else-if="props.state.status === 'error'" class="py-6 flex items-center gap-3 flex-wrap">
    <span>{{ props.state.error }}</span>
    <button class="btn btn-secondary" @click="data.retry(props.state)">Retry</button>
  </div>
  <slot v-else />
</template>
