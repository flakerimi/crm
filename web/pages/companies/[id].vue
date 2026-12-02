<script lang="ts">
// The companies are made after the build, so this page is built once, as a
// shell, and served for every /companies/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import CompanyView from '../../components/CompanyView.vue'

useHead({ title: 'Company', description: 'One company the app keeps.' })
</script>

<template>
  <AppFrame current="/companies">
    <Page title="Company">
      <Section>
        <Island when="load" :component="CompanyView" />
      </Section>
    </Page>
  </AppFrame>
</template>
