<script setup vapor lang="ts">
// Companies. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import CompaniesScreen from '../../components/CompaniesScreen.vue'

useHead({ title: 'Companies', description: 'The companies the app keeps.' })
</script>

<template>
  <Island when="load" :component="CompaniesScreen" />
</template>
