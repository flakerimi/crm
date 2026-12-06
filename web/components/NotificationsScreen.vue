<script setup vapor lang="ts">
// The /notifications screen: the frame, and in its keyed workspace slot NotificationsPanel,
// which holds every list, dialog and pending answer (docs/ui.md, Frame).
import AppFrame from './AppFrame.vue'
import NotificationsPanel from './NotificationsPanel.vue'
</script>

<template>
  <AppFrame current="/notifications">
    <NotificationsPanel />
  </AppFrame>
</template>
