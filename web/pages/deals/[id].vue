<script lang="ts">
// The deals are made after the build, so this page is built once, as a
// shell, and served for every /deals/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
// Deal. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import DealScreen from '../../components/DealScreen.vue'

// The id in the address is the page's prop; the screen reads it from the
// address, in the browser: the build draws this page once, for every id.
defineProps<{ id: string }>()

useHead({ title: 'Deal', description: 'One deal the app keeps.' })
</script>

<template>
  <Island when="load" :component="DealScreen" />
</template>
