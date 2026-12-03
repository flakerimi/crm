<script setup vapor lang="ts">
// Pipeline. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import PipelineScreen from '../../components/PipelineScreen.vue'

useHead({ title: 'Pipeline', description: 'The deals as a board, a column per stage.' })
</script>

<template>
  <Island when="load" :component="PipelineScreen" />
</template>
