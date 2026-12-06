<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import PasswordForm from '../components/PasswordForm.vue'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Set a password · Juniper CRM', description: 'Set the password a mailed link is for.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Set a password">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Set a password</h1>
            <p class="crm-eyebrow">Set the password a mailed link is for.</p>
          </Stack>
        </template>
        <Section>
          <Card>
            <Island when="load" :component="PasswordForm" />
          </Card>
        </Section>
      </Page>
    </Container>
  </div>
</template>
