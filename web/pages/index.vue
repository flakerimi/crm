<script setup vapor lang="ts">
// Dashboard. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import DashboardScreen from '../components/DashboardScreen.vue'

useHead({ title: 'Dashboard', description: 'The pipeline, as it changes.' })
</script>

<template>
  <Island when="load" :component="DashboardScreen" />
</template>
