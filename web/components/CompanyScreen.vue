<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import CompanyView from './CompanyView.vue'
</script>

<template>
  <AppFrame current="/companies">
    <CompanyView />
  </AppFrame>
</template>
