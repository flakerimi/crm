<script setup vapor lang="ts">
// The screen of /activities, and its one island: the frame, and
// ActivitiesTable inside it.
import AppFrame from './AppFrame.vue'
import ActivitiesTable from './ActivitiesTable.vue'
</script>

<template>
  <AppFrame current="/activities">
    <Page title="Activities">
      <Section>
        <ActivitiesTable />
      </Section>
    </Page>
  </AppFrame>
</template>
