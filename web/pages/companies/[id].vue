<script lang="ts">
// The companies are made after the build, so this page is built once, as a
// shell, and served for every /companies/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
// Company. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import CompanyScreen from '../../components/CompanyScreen.vue'

// The id in the address is the page's prop; the screen reads it from the
// address, in the browser: the build draws this page once, for every id.
defineProps<{ id: string }>()

useHead({ title: 'Company', description: 'One company the app keeps.' })
</script>

<template>
  <Island when="load" :component="CompanyScreen" />
</template>
