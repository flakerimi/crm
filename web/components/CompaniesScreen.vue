<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import CompaniesTable from './CompaniesTable.vue'
</script>

<template>
  <AppFrame current="/companies">
    <Page title="Companies">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1>Companies</h1>
        </Stack>
      </template>
      <Section>
        <CompaniesTable />
      </Section>
    </Page>
  </AppFrame>
</template>
