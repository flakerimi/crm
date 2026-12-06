<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import ActivitiesTable from './ActivitiesTable.vue'
</script>

<template>
  <AppFrame current="/activities">
    <Page title="Activities">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1>Activities</h1>
        </Stack>
      </template>
      <Section>
        <ActivitiesTable />
      </Section>
    </Page>
  </AppFrame>
</template>
