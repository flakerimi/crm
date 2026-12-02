<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import PipelineBoard from '../../components/PipelineBoard.vue'

useHead({ title: 'Pipeline', description: 'The deals as a board, a column per stage.' })
</script>

<template>
  <AppFrame current="/pipeline">
    <Page title="Pipeline" description="Move a deal to another stage from its card.">
      <Section>
        <Island when="load" :component="PipelineBoard" />
      </Section>
    </Page>
  </AppFrame>
</template>
