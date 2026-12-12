<script setup lang="ts">
const conn = useConnection()
const badges = useBadges()
const route = useRoute()
useEvents()
useShortcuts()
const { help, palette, quickLog, addPerson } = overlays
onMounted(() => badges.refetch())
</script>

<template>
  <div class="app-frame min-h-dvh flex flex-col">
    <a href="#main" class="sr-only-focusable fixed left-2 top-2 z-50 btn btn-secondary">Skip to content</a>
    <AppHeader />
    <div class="sheet flex-1 flex flex-col">
      <div v-if="conn.offline.value" role="alert" class="bg-ink text-bg text-center text-meta font-medium py-2 px-4">
        Can't reach the server. Retrying.
      </div>
      <main id="main" class="flex-1 w-full max-w-[1200px] mx-auto px-3 sm:px-4 pt-4" :class="route.meta.flush ? 'flex flex-col' : 'pb-20'">
        <slot />
      </main>
    </div>
    <ToastRegion />
    <DuckParty />
    <ShortcutsDialog v-model:open="help" />
    <CommandPalette v-model:open="palette" />
    <AppDialog v-model:open="quickLog" title="Log entry">
      <LogEntryForm bare @added="quickLog = false" />
    </AppDialog>
    <PersonDialog v-model:open="addPerson" />
  </div>
</template>
