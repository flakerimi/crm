<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import ForgotForm from '../components/ForgotForm.vue'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Reset password · Juniper CRM', description: 'Ask for a link that sets a new password.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Reset password">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Reset password</h1>
            <p class="crm-eyebrow">Ask for a link that sets a new password.</p>
          </Stack>
        </template>
        <Section>
          <Card>
            <Island when="load" :component="ForgotForm" />
          </Card>
        </Section>
      </Page>
    </Container>
  </div>
</template>
