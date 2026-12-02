<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import ActivitiesTable from '../../components/ActivitiesTable.vue'

useHead({ title: 'Activities', description: 'The activities the app keeps.' })
</script>

<template>
  <AppFrame current="/activities">
    <Page title="Activities">
      <Section>
        <Island when="load" :component="ActivitiesTable" />
      </Section>
    </Page>
  </AppFrame>
</template>
