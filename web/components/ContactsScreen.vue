<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import ContactsTable from './ContactsTable.vue'
</script>

<template>
  <AppFrame current="/contacts">
    <Page title="Contacts">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1>Contacts</h1>
        </Stack>
      </template>
      <Section>
        <ContactsTable />
      </Section>
    </Page>
  </AppFrame>
</template>
