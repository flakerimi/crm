<script lang="ts">
// The activities are made after the build, so this page is built once, as a
// shell, and served for every /activities/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import ActivityView from '../../components/ActivityView.vue'

useHead({ title: 'Activity', description: 'One activity the app keeps.' })
</script>

<template>
  <AppFrame current="/activities">
    <Page title="Activity">
      <Section>
        <Island when="load" :component="ActivityView" />
      </Section>
    </Page>
  </AppFrame>
</template>
