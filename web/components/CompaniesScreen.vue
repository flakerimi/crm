<script setup vapor lang="ts">
// The screen of /companies, and its one island: the frame, and
// CompaniesTable inside it.
import AppFrame from './AppFrame.vue'
import CompaniesTable from './CompaniesTable.vue'
</script>

<template>
  <AppFrame current="/companies">
    <Page title="Companies">
      <Section>
        <CompaniesTable />
      </Section>
    </Page>
  </AppFrame>
</template>
