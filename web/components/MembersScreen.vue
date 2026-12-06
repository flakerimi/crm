<script setup vapor lang="ts">
// The /members screen: the frame, and in its keyed workspace slot MembersPanel,
// which holds every list, dialog and pending answer (docs/ui.md, Frame).
import AppFrame from './AppFrame.vue'
import MembersPanel from './MembersPanel.vue'
</script>

<template>
  <AppFrame current="/members">
    <MembersPanel />
  </AppFrame>
</template>
