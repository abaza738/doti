<script setup lang="ts">
// Home for visitors who are not signed in; the others go to Now.
definePageMeta({ layout: 'bare' })
onMounted(() => useMe().applyTheme())
const features = [
  ['Tasks', 'Plan the day, time each task and clock in and out.'],
  ['Daily log', 'Write down what you did, with people and tags.'],
  ['People', 'Track what you owe others and what they owe you.'],
  ['Goals', 'Check in every month and collect evidence for your next review.'],
  ['Weekly review', 'Go over the week in six steps.'],
]
</script>

<template>
  <div class="card w-full max-w-[520px] p-6 sm:p-8">
    <h1 class="text-title font-display font-semibold flex items-center gap-3"><AppMark />doti</h1>
    <p class="mt-2">A personal work tracker for your tasks, your time and what you got done.</p>
    <dl class="mt-6 grid gap-x-6 gap-y-3 sm:grid-cols-[auto_1fr]">
      <template v-for="[name, text] in features" :key="name">
        <dt class="font-semibold">{{ name }}</dt>
        <dd class="text-muted max-sm:-mt-3">{{ text }}</dd>
      </template>
    </dl>
    <h2 class="mt-6 font-semibold">Your Google account</h2>
    <p class="mt-1 text-muted">doti asks Google for your name, email address and profile picture. They are used to create your account, sign you in and show who is signed in. doti cannot see your Gmail, Drive or Calendar.</p>
    <GoogleSignIn class="mt-6" />
  </div>
</template>
