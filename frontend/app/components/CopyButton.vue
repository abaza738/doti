<script setup lang="ts">
// Copies text. Says "Copied" for 2 seconds. If the clipboard is blocked,
// shows the text selected in a read-only box to copy by hand.
const props = withDefaults(defineProps<{ text: () => string; label?: string; variant?: 'secondary' | 'quiet' | 'primary' }>(), {
  label: 'Copy as text', variant: 'secondary',
})
const copied = ref(false)
const fallback = ref('')
const box = ref<HTMLTextAreaElement>()

async function copy() {
  const text = props.text()
  try {
    await navigator.clipboard.writeText(text)
    fallback.value = ''
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
    fallback.value = text
    await nextTick()
    box.value?.focus()
    box.value?.select()
  }
}
</script>

<template>
  <div class="contents">
    <button type="button" class="btn" :class="`btn-${variant}`" @click="copy">
      <span aria-live="polite">{{ copied ? 'Copied' : label }}</span>
    </button>
    <textarea v-if="fallback" ref="box" readonly class="field mt-2 w-full font-sans" rows="6" :value="fallback" aria-label="Text to copy" />
  </div>
</template>
