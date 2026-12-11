<script setup lang="ts">
const store = useToasts()
</script>

<template>
  <div aria-live="polite" class="fixed z-50 bottom-4 inset-x-4 flex flex-col items-center gap-2 pointer-events-none">
    <TransitionGroup name="fade">
      <div
        v-for="t in store.toasts" :key="t.id"
        class="pointer-events-auto flex items-center gap-3 max-w-full rounded-card pl-4 pr-2 min-h-12 py-1 bg-ink text-bg shadow-lg"
        :role="t.kind === 'error' ? 'alert' : 'status'"
      >
        <span class="min-w-0">{{ t.message }}</span>
        <button
          v-if="t.action" class="btn h-9 px-3 font-semibold underline underline-offset-4"
          @click="t.action.run(); store.dismiss(t.id)"
        >
          {{ t.action.label }}
        </button>
        <button class="btn btn-icon h-9 w-9 opacity-70" aria-label="Dismiss" @click="store.dismiss(t.id)">
          <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true"><path d="M3 3l8 8M11 3l-8 8" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
