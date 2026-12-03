<script lang="ts">
// The contacts are made after the build, so this page is built once, as a
// shell, and served for every /contacts/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
// Contact. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import ContactScreen from '../../components/ContactScreen.vue'

// The id in the address is the page's prop; the screen reads it from the
// address, in the browser: the build draws this page once, for every id.
defineProps<{ id: string }>()

useHead({ title: 'Contact', description: 'One contact the app keeps.' })
</script>

<template>
  <Island when="load" :component="ContactScreen" />
</template>
