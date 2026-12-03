<script setup vapor lang="ts">
// Deals. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import DealsScreen from '../../components/DealsScreen.vue'

useHead({ title: 'Deals', description: 'The deals the app keeps.' })
</script>

<template>
  <Island when="load" :component="DealsScreen" />
</template>
