<script setup lang="ts">
definePageMeta({ layout: 'bare' })
const route = useRoute()
const api = useApi()
const errors: Record<string, string> = {
  not_allowed: 'This account is not allowed to use Work Ledger.',
  oauth_failed: 'Sign-in failed. Try again.',
  oauth_cancelled: 'Sign-in was cancelled.',
}
const error = computed(() => errors[String(route.query.error ?? '')] ?? '')
const tz = import.meta.client ? Intl.DateTimeFormat().resolvedOptions().timeZone : 'UTC'
const start = (p: string) => `${api.base}/auth/${p}/start?tz=${encodeURIComponent(tz)}`
onMounted(() => useMe().applyTheme())
</script>

<template>
  <div class="card w-full max-w-[380px] p-6 sm:p-8">
    <h1 class="text-section font-semibold">Work Ledger</h1>
    <p class="text-muted mt-1">Sign in to continue.</p>
    <p v-if="error" role="alert" class="mt-4 rounded-field border border-accent px-3 py-2">{{ error }}</p>
    <div class="mt-6 flex flex-col gap-2">
      <a :href="start('google')" class="btn btn-primary w-full">Sign in with Google</a>
      <a :href="start('github')" class="btn btn-secondary w-full">Sign in with GitHub</a>
    </div>
  </div>
</template>
