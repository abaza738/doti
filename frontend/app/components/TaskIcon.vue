<script lang="ts">
// 16px grid
const paths = {
  play: 'M5 3.2v9.6L12.6 8z',
  check: 'M3 8.6l3.3 3.2L13 4.6',
  park: 'M8 2v7M5 6.2 8 9.2l3-3M2.5 9.5v4h11v-4',
  up: 'M8 13V4M4.5 7 8 3.5 11.5 7',
  edit: 'M3 13l.7-3L10.5 3.2l2.3 2.3L6 12.3z',
  more: 'M3.5 8h.01M8 8h.01M12.5 8h.01',
  plus: 'M8 3v10M3 8h10',
  trash: 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5',
}
</script>

<script setup lang="ts">
defineProps<{ name: keyof typeof paths; size?: number }>()
</script>

<template>
  <svg
    :width="size ?? 16" :height="size ?? 16" viewBox="0 0 16 16" fill="none" stroke="currentColor" :stroke-width="name === 'more' ? 2.25 : 1.75"
    stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"
  >
    <path :d="paths[name]" :fill="name === 'play' ? 'currentColor' : 'none'" />
  </svg>
</template>
