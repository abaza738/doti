<script setup lang="ts">
// A task opened in its row: what can be done with it, and its notes.
import type { Task } from '~/types'

const props = defineProps<{ task: Task; kind: 'queue' | 'parked' | 'done' }>()
defineEmits<{ edit: [] }>()
const actions = useActions()
const go = (to: Task['status']) => actions.transitionTask(props.task.id, to).catch(() => {})
const today = () => actions.moveToToday(props.task).catch(() => {})
</script>

<template>
  <div class="pt-1.5 pb-2">
    <div class="flex flex-wrap gap-1.5 mb-2">
      <button v-if="kind === 'done'" type="button" class="key" aria-label="Reopen" title="Reopen" @click="go('open')"><TaskIcon name="up" /></button>
      <template v-else>
        <button type="button" class="key is-main" aria-label="Start" title="Start" @click="go('active')"><TaskIcon name="play" /></button>
        <button v-if="kind === 'parked'" type="button" class="key" aria-label="Move to today" title="Move to today" @click="today"><TaskIcon name="up" /></button>
        <button v-else type="button" class="key" aria-label="Finish" title="Finish" @click="go('done')"><TaskIcon name="check" /></button>
        <ParkMenu :task="task"><button type="button" class="key" aria-label="Park" title="Park"><TaskIcon name="park" /></button></ParkMenu>
      </template>
      <button type="button" class="key" aria-label="Edit" title="Edit" @click="$emit('edit')"><TaskIcon name="edit" /></button>
      <TaskMenu v-if="kind !== 'done'" :task="task" trigger-class="key" />
    </div>
    <TaskNotes :task="task" />
  </div>
</template>
