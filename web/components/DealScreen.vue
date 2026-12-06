<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import DealView from './DealView.vue'
</script>

<template>
  <AppFrame current="/deals">
    <DealView />
  </AppFrame>
</template>
