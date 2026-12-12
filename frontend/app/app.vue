<script setup lang="ts">
const me = useMe()
</script>

<template>
  <main v-if="me.unreachable" class="min-h-dvh grid place-items-center p-4">
    <p role="alert" class="font-medium">Can't reach the server. Retrying.</p>
  </main>
  <NuxtLayout v-else>
    <NuxtPage />
  </NuxtLayout>
</template>
