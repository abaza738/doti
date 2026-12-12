<script setup lang="ts">
const open = defineModel<boolean>('open', { required: true })
const mod = import.meta.client && /Mac|iPhone|iPad/.test(navigator.platform) ? 'Cmd' : 'Ctrl'
const groups = [
  {
    title: 'Anywhere',
    rows: [
      [[`${mod} K`], 'Command palette'],
      [['/'], 'Search'],
      [['c'], 'Log an entry'],
      [['n'], 'Focus the add form'],
      [['1', '6'], 'Go to tab 1 to 6'],
      [['g', 'n l p o w r'], 'Go to a tab by letter'],
      [['g f'], 'Open Focus'],
      [['g s'], 'Go to Settings'],
      [['t'], 'Switch light or dark theme'],
      [[`${mod} Z`], 'Undo last change'],
      [['?'], 'Show shortcuts'],
    ],
  },
  {
    title: 'Lists',
    rows: [
      [['j', 'k'], 'Next or previous item'],
      [['e'], 'Edit'],
      [['x'], 'Delete'],
      [['Enter'], 'Open or edit'],
      [['w'], 'Save log entry as win'],
      [['r'], 'Reopen log entry'],
      [['Space'], 'Mark commitment done'],
      [['d'], 'Drop or reopen commitment'],
      [['Shift ↑', 'Shift ↓'], 'Move goal or task up or down'],
      [['Space'], 'Start or pause task'],
      [['Enter'], 'Finish task'],
      [['p'], 'Park task'],
      [['Esc'], 'Cancel editing, leave the list'],
    ],
  },
] as const
</script>

<template>
  <AppDialog v-model:open="open" title="Keyboard shortcuts" wide>
    <div class="grid gap-x-6 sm:grid-cols-2">
      <section v-for="g in groups" :key="g.title">
        <h3 class="meta font-semibold mb-1">{{ g.title }}</h3>
        <dl class="divide-y divide-line">
          <div v-for="[keys, label] in g.rows" :key="label" class="flex items-center justify-between py-1.5 gap-3">
            <dt>{{ label }}</dt>
            <dd class="flex gap-1 shrink-0">
              <kbd v-for="k in keys" :key="k" class="kbd">{{ k }}</kbd>
            </dd>
          </div>
        </dl>
      </section>
    </div>
  </AppDialog>
</template>
