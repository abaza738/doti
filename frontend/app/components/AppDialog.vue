<script setup lang="ts">
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'

defineProps<{ title: string; description?: string; wide?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="dialog-overlay fixed inset-0 z-40 bg-black/40" />
      <DialogContent
        class="dialog outline-none fixed z-50 left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 w-[calc(100vw-32px)] max-h-[calc(100dvh-32px)] overflow-y-auto bg-card rounded-card p-4"
        :class="wide ? 'max-w-[640px]' : 'max-w-[440px]'"
        :style="{ boxShadow: 'var(--shadow-float)' }"
      >
        <DialogTitle class="text-section font-semibold">{{ title }}</DialogTitle>
        <DialogDescription v-if="description" class="text-muted mt-1">{{ description }}</DialogDescription>
        <div class="mt-4">
          <slot />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.dialog[data-state='open'] { animation: dialog-in var(--t-dialog-in) var(--ease-out); }
.dialog-overlay[data-state='open'] { animation: overlay-in var(--t-dialog-in) ease-out; }
@keyframes dialog-in { from { opacity: 0; transform: translate(-50%, -48%) scale(0.98); } }
@keyframes overlay-in { from { opacity: 0; } }
@media (prefers-reduced-motion: reduce) {
  .dialog[data-state='open'], .dialog-overlay[data-state='open'] { animation: none; }
}
</style>
