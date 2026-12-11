<script setup lang="ts">
const conn = useConnection()
const badges = useBadges()
useEvents()
const shortcutsOpen = useShortcuts()
onMounted(() => badges.refetch())
</script>

<template>
  <div class="min-h-dvh flex flex-col">
    <a href="#main" class="sr-only-focusable fixed left-2 top-2 z-50 btn btn-secondary">Skip to content</a>
    <AppHeader />
    <TabBar />
    <div v-if="conn.offline.value" role="alert" class="bg-ink text-bg text-center text-meta font-medium py-2 px-4">
      Can't reach the server. Retrying.
    </div>
    <main id="main" class="flex-1 w-full max-w-[1200px] mx-auto px-4 sm:px-6 pt-6 pb-24">
      <slot />
    </main>
    <ToastRegion />
    <ShortcutsDialog v-model:open="shortcutsOpen" />
  </div>
</template>
