<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import DealsTable from './DealsTable.vue'
</script>

<template>
  <AppFrame current="/deals">
    <Page title="Deals">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1>Deals</h1>
        </Stack>
      </template>
      <template #actions>
        <Button to="/pipeline" label="Board view" icon="kanban" variant="outline" tone="neutral" size="sm" />
      </template>
      <Section>
        <DealsTable />
      </Section>
    </Page>
  </AppFrame>
</template>
