<script setup vapor lang="ts">
// The screen of /deals, and its one island: the frame, and
// DealsTable inside it.
import AppFrame from './AppFrame.vue'
import DealsTable from './DealsTable.vue'
</script>

<template>
  <AppFrame current="/deals">
    <Page title="Deals">
      <Section>
        <DealsTable />
      </Section>
    </Page>
  </AppFrame>
</template>
