<script setup vapor lang="ts">
// Screen for /pipeline: back link to Overview, Pipeline heading, Log activity
// button, and the full interactive stage board.
import { ref } from 'vue'
import AppFrame from './AppFrame.vue'
import LogActivityDialog from './LogActivityDialog.vue'
import PipelineBoard from './PipelineBoard.vue'

const refreshCount = ref(0)
</script>

<template>
  <AppFrame current="/pipeline">
    <Page title="Pipeline">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1>Pipeline</h1>
        </Stack>
      </template>
      <template #actions>
        <LogActivityDialog @saved="refreshCount++" />
      </template>
      <Section class="crm-board-section" title="Recent deals by stage">
        <PipelineBoard :refresh-token="refreshCount" />
      </Section>
    </Page>
  </AppFrame>
</template>
