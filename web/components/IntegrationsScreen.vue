<script setup vapor lang="ts">
// The /integrations screen: the frame, and in its keyed workspace slot IntegrationsPanel,
// which holds every list, dialog and pending answer (docs/ui.md, Frame).
import AppFrame from './AppFrame.vue'
import IntegrationsPanel from './IntegrationsPanel.vue'
</script>

<template>
  <AppFrame current="/integrations">
    <IntegrationsPanel />
  </AppFrame>
</template>
