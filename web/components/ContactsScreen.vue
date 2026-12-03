<script setup vapor lang="ts">
// The screen of /contacts, and its one island: the frame, and
// ContactsTable inside it.
import AppFrame from './AppFrame.vue'
import ContactsTable from './ContactsTable.vue'
</script>

<template>
  <AppFrame current="/contacts">
    <Page title="Contacts">
      <Section>
        <ContactsTable />
      </Section>
    </Page>
  </AppFrame>
</template>
