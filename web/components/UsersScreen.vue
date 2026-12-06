<script setup vapor lang="ts">
import AppFrame from './AppFrame.vue'
import UsersPanel from './UsersPanel.vue'
</script>

<template>
  <AppFrame current="/users" unscoped>
    <Page title="Users" description="Who has an account, and the invitations not yet taken.">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1 class="weft-page__title">Users</h1>
          <p class="crm-eyebrow">App-wide accounts and roles across the CRM instance.</p>
        </Stack>
      </template>
      <Section>
        <UsersPanel />
      </Section>
    </Page>
  </AppFrame>
</template>
