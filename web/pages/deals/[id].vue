<script lang="ts">
// The deals are made after the build, so this page is built once, as a shell,
// and served for every /deals/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import DealView from '../../components/DealView.vue'

useHead({ title: 'Deal', description: 'One deal the app keeps.' })
</script>

<template>
  <AppFrame current="/deals">
    <Page title="Deal">
      <Section>
        <Island when="load" :component="DealView" />
      </Section>
    </Page>
  </AppFrame>
</template>
