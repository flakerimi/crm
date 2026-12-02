<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../components/AppFrame.vue'
import PipelineOverview from '../components/PipelineOverview.vue'
import DealsTable from '../components/DealsTable.vue'

useHead({ title: 'Dashboard', description: 'The pipeline, what was won and what is still to do.' })
</script>

<template>
  <AppFrame current="/">
    <Page title="Dashboard" description="The pipeline, as it changes.">
      <Section>
        <Island when="load" :component="PipelineOverview" />
      </Section>
      <Section title="Deals">
        <Island when="load" :component="DealsTable" />
      </Section>
    </Page>
  </AppFrame>
</template>
