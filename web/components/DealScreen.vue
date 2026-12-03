<script setup vapor lang="ts">
// The screen of /deals/<id>, and its one island: the frame, and
// one deal inside it, which DealView reads by the id in the address.
import AppFrame from './AppFrame.vue'
import DealView from './DealView.vue'
</script>

<template>
  <AppFrame current="/deals">
    <Page title="Deal">
      <Section>
        <DealView />
      </Section>
    </Page>
  </AppFrame>
</template>
