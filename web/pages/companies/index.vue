<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import CompaniesTable from '../../components/CompaniesTable.vue'

useHead({ title: 'Companies', description: 'The companies the app keeps.' })
</script>

<template>
  <AppFrame current="/companies">
    <Page title="Companies">
      <Section>
        <Island when="load" :component="CompaniesTable" />
      </Section>
    </Page>
  </AppFrame>
</template>
