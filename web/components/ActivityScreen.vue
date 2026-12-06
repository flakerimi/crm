<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import ActivityView from './ActivityView.vue'
</script>

<template>
  <AppFrame current="/activities">
    <ActivityView />
  </AppFrame>
</template>
