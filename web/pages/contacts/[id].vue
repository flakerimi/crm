<script lang="ts">
// The contacts are made after the build, so this page is built once, as a
// shell, and served for every /contacts/<id>; its island reads the id.
export const runtime = true
</script>

<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import ContactView from '../../components/ContactView.vue'

useHead({ title: 'Contact', description: 'One contact the app keeps.' })
</script>

<template>
  <AppFrame current="/contacts">
    <Page title="Contact">
      <Section>
        <Island when="load" :component="ContactView" />
      </Section>
    </Page>
  </AppFrame>
</template>
