<script setup vapor lang="ts">
// The front page's screen, and its one island: the frame, and inside it the
// pipeline over the deals themselves.
import AppFrame from './AppFrame.vue'
import DealsTable from './DealsTable.vue'
import PipelineOverview from './PipelineOverview.vue'
</script>

<template>
  <AppFrame current="/">
    <Page title="Dashboard" description="The pipeline, as it changes.">
      <template #actions><Button to="/pipeline" label="Pipeline board" variant="outline" tone="neutral" size="sm" /></template>
      <Section>
        <PipelineOverview />
      </Section>
      <Section title="Deals">
        <DealsTable />
      </Section>
    </Page>
  </AppFrame>
</template>
