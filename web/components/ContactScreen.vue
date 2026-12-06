<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import ContactView from './ContactView.vue'
</script>

<template>
  <AppFrame current="/contacts">
    <ContactView />
  </AppFrame>
</template>
