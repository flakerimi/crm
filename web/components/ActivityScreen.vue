<script setup vapor lang="ts">
// The screen of /activities/<id>, and its one island: the frame, and
// one activity inside it, which ActivityView reads by the id in the address.
import AppFrame from './AppFrame.vue'
import ActivityView from './ActivityView.vue'
</script>

<template>
  <AppFrame current="/activities">
    <Page title="Activity">
      <Section>
        <ActivityView />
      </Section>
    </Page>
  </AppFrame>
</template>
