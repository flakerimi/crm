<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import AppFrame from '../../components/AppFrame.vue'
import ContactsTable from '../../components/ContactsTable.vue'

useHead({ title: 'Contacts', description: 'The contacts the app keeps.' })
</script>

<template>
  <AppFrame current="/contacts">
    <Page title="Contacts">
      <Section>
        <Island when="load" :component="ContactsTable" />
      </Section>
    </Page>
  </AppFrame>
</template>
