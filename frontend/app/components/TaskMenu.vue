<script setup lang="ts">
// The less common things to do with a task. More items go in the slot.
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import type { Entry } from '~/types'

const props = defineProps<{ task: Entry; triggerClass: string }>()
const actions = useActions()
const drop = () => actions.transitionEntry(props.task.id, 'dropped').catch(() => {})
</script>

<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger :class="triggerClass" aria-label="More" title="More"><TaskIcon name="more" /></DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="menu" align="start" :side-offset="4">
        <slot />
        <DropdownMenuItem class="menu-item" @select="drop">Drop</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
