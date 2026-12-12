<script setup lang="ts">
// The less common things to do with a task. More items go in the slot.
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import type { Task } from '~/types'

const props = defineProps<{ task: Task; triggerClass: string }>()
const actions = useActions()
const go = (to: Task['status'], extra = {}) => actions.transitionTask(props.task.id, to, extra).catch(() => {})
</script>

<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger :class="triggerClass" aria-label="More" title="More"><TaskIcon name="more" /></DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="menu" align="start" :side-offset="4">
        <DropdownMenuItem class="menu-item" @select="go('done', { log: true })">Finish and add to the log</DropdownMenuItem>
        <slot />
        <DropdownMenuItem class="menu-item" @select="go('dropped')">Drop</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
