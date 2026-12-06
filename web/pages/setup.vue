<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import SetupForm from '../components/SetupForm.vue'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Set up the owner · Juniper CRM', description: 'Choose the owner’s password.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Set up the owner">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Set up the owner</h1>
            <p class="crm-eyebrow">Choose the password of the owner, whose email is AUTH_OWNER_EMAIL in .env.</p>
          </Stack>
        </template>
        <Section>
          <Card>
            <Island when="load" :component="SetupForm" />
          </Card>
        </Section>
      </Page>
    </Container>
  </div>
</template>
