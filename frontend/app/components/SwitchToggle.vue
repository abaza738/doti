<script setup lang="ts">
defineProps<{ label: string }>()
const model = defineModel<boolean>({ required: true })
</script>

<template>
  <button type="button" role="switch" :aria-checked="model" :aria-label="label" class="switch" @click="model = !model">
    <span />
  </button>
</template>

<style scoped>
.switch { width: 44px; height: 26px; border-radius: 999px; padding: 3px; background: var(--line); transition: background-color var(--t-fast); flex-shrink: 0; }
.switch span { display: block; width: 20px; height: 20px; border-radius: 999px; background: var(--card); transition: transform var(--t-fast) var(--ease-out); }
.switch[aria-checked='true'] { background: var(--ink); }
.switch[aria-checked='true'] span { transform: translateX(18px); background: var(--bg); }
@media (prefers-reduced-motion: reduce) { .switch span { transition: none; } }
</style>
