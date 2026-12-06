<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import RegisterForm from '../components/RegisterForm.vue'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Sign up · Juniper CRM', description: 'Ask for a link that finishes signing up.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Sign up">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Sign up</h1>
            <p class="crm-eyebrow">Ask for a link that finishes signing up.</p>
          </Stack>
        </template>
        <Section>
          <Card>
            <Island when="load" :component="RegisterForm" />
          </Card>
        </Section>
      </Page>
    </Container>
  </div>
</template>
