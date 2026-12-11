<script setup lang="ts">
const open = defineModel<boolean>('open', { required: true })
const mod = import.meta.client && /Mac|iPhone|iPad/.test(navigator.platform) ? 'Cmd' : 'Ctrl'
const rows = [
  [['/', `${mod} K`], 'Search'],
  [['g l'], 'Go to Daily log'],
  [['g p'], 'Go to People'],
  [['g o'], 'Go to Goals'],
  [['g w'], 'Go to Review evidence'],
  [['g r'], 'Go to Weekly review'],
  [['n'], 'Focus the add form'],
  [['Esc'], 'Cancel editing, close dialogs'],
  [['?'], 'Show shortcuts'],
] as const
</script>

<template>
  <AppDialog v-model:open="open" title="Keyboard shortcuts">
    <dl class="divide-y divide-line">
      <div v-for="[keys, label] in rows" :key="label" class="flex items-center justify-between py-2 gap-4">
        <dt>{{ label }}</dt>
        <dd class="flex gap-1">
          <kbd v-for="k in keys" :key="k" class="chip font-sans">{{ k }}</kbd>
        </dd>
      </div>
    </dl>
  </AppDialog>
</template>
