<script setup lang="ts">
// Park a task until a day, or with no date. The slot is the button that opens it.
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuSeparator, DropdownMenuTrigger } from 'reka-ui'
import type { Entry } from '~/types'
import { addDays, weekStartOf } from '~/utils/dates'

const props = defineProps<{ task: Entry }>()
const actions = useActions()
const me = useMe()
const tomorrow = computed(() => addDays(me.today, 1))
const nextWeek = computed(() => addDays(weekStartOf(me.today, me.weekStart), 7))
const park = (parkUntil?: string) => actions.transitionEntry(props.task.id, 'parked', parkUntil ? { parkUntil } : {}).catch(() => {})

const dateOpen = ref(false)
const date = ref('')
const dateId = useId()
function parkOn() {
  if (!date.value) return
  park(date.value)
  dateOpen.value = false
}
</script>

<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger as-child><slot /></DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="menu" align="start" :side-offset="4">
        <DropdownMenuItem class="menu-item" @select="park(tomorrow)">Until tomorrow</DropdownMenuItem>
        <DropdownMenuItem class="menu-item" @select="park(nextWeek)">Until next week</DropdownMenuItem>
        <DropdownMenuItem class="menu-item" @select="date = tomorrow; dateOpen = true">Until a date…</DropdownMenuItem>
        <DropdownMenuSeparator class="h-px bg-line my-1" />
        <DropdownMenuItem class="menu-item" @select="park()">No date</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
  <AppDialog v-model:open="dateOpen" title="Park until">
    <form class="flex gap-2" @submit.prevent="parkOn">
      <label :for="dateId" class="sr-only">Date</label>
      <input :id="dateId" v-model="date" type="date" class="field" :min="tomorrow" required>
      <button type="submit" class="btn btn-primary">Park</button>
    </form>
  </AppDialog>
</template>
