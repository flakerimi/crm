<script setup vapor lang="ts">
import AccountPanel from './AccountPanel.vue'
import AppFrame from './AppFrame.vue'
</script>

<template>
  <AppFrame current="/account" unscoped>
    <Container style="--weft-page-max: 44rem">
      <Page title="Profile" description="Your name, password, sessions and API keys.">
        <template #header>
          <Stack :gap="1">
            <Link to="/" class="crm-back">‹ Overview</Link>
            <h1 class="weft-page__title">Profile</h1>
            <p class="crm-eyebrow">Your name, password, sessions and API keys.</p>
          </Stack>
        </template>
        <Section>
          <AccountPanel />
        </Section>
      </Page>
    </Container>
  </AppFrame>
</template>
