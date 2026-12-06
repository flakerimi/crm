<script setup vapor lang="ts">
// Sales overview screen (crm-ui v13, /): workspace + date eyebrow, Sales
// overview heading, Log activity button, metrics, regular-weight Recent deals
// by stage board, and Due today follow-up agenda.
import { computed, ref } from 'vue'
import { workspace } from '../workspace.ts'
import AppFrame from './AppFrame.vue'
import LogActivityDialog from './LogActivityDialog.vue'
import PipelineOverview from './PipelineOverview.vue'

const refreshCount = ref(0)

const todayLabel = computed(() =>
  new Date().toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' }),
)
</script>

<template>
  <AppFrame current="/">
    <Page title="Sales overview">
      <template #header>
        <Stack :gap="1">
          <span class="crm-eyebrow">{{ workspace?.name ?? 'Workspace' }} · {{ todayLabel }}</span>
          <h1>Sales overview</h1>
        </Stack>
      </template>
      <template #actions>
        <LogActivityDialog @saved="refreshCount++" />
      </template>
      <PipelineOverview :refresh-token="refreshCount" />
    </Page>
  </AppFrame>
</template>
