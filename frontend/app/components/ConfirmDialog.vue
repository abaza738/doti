<script setup lang="ts">
// In-app confirmation for destructive actions. Focus is trapped while open
// and returns to the trigger on close.
const props = defineProps<{ title: string; description?: string; confirmLabel: string; requireText?: string }>()
const emit = defineEmits<{ confirm: [] }>()
const open = defineModel<boolean>('open', { required: true })
const typed = ref('')
const error = ref('')
watch(open, (v) => { if (v) { typed.value = ''; error.value = '' } })

function confirm() {
  if (props.requireText && typed.value.trim().toLowerCase() !== props.requireText) {
    error.value = `Type "${props.requireText}" to confirm`
    return
  }
  emit('confirm')
  open.value = false
}
</script>

<template>
  <AppDialog v-model:open="open" :title="title" :description="description">
    <form @submit.prevent="confirm">
      <div v-if="requireText" class="mb-4">
        <label class="label" for="confirm-text">Type "{{ requireText }}"</label>
        <input id="confirm-text" v-model="typed" class="field" autocomplete="off" :aria-invalid="!!error" aria-describedby="confirm-error">
        <p v-if="error" id="confirm-error" class="field-error">{{ error }}</p>
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="open = false">Cancel</button>
        <button type="submit" class="btn btn-primary">{{ confirmLabel }}</button>
      </div>
    </form>
  </AppDialog>
</template>
