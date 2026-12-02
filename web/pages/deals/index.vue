<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import DealsTable from '../../components/DealsTable.vue'

useHead({ title: 'Deals', description: 'The deals the app keeps.' })
</script>

<template>
  <AppFrame current="/deals">
    <Page title="Deals">
      <Section>
        <Island when="load" :component="DealsTable" />
      </Section>
    </Page>
  </AppFrame>
</template>
