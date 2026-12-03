<script setup vapor lang="ts">
// The screen of /pipeline, and its one island: the frame, and
// PipelineBoard inside it.
import AppFrame from './AppFrame.vue'
import PipelineBoard from './PipelineBoard.vue'
</script>

<template>
  <AppFrame current="/pipeline">
    <Page title="Pipeline" description="Move a deal to another stage from its card.">
      <Section>
        <PipelineBoard />
      </Section>
    </Page>
  </AppFrame>
</template>
