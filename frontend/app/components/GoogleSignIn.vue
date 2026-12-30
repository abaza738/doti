<script setup lang="ts">
const api = useApi()
const tz = import.meta.client ? Intl.DateTimeFormat().resolvedOptions().timeZone : 'UTC'
const href = `${api.base}/auth/google/start?tz=${encodeURIComponent(tz)}`
</script>

<template>
  <div>
    <a :href="href" class="btn btn-primary w-full">Sign in with Google</a>
    <p class="meta mt-4"><a href="/privacy" class="underline">Privacy policy</a> · <a href="/terms" class="underline">Terms of service</a></p>
  </div>
</template>
