<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import LoginForm from '../components/LoginForm.vue'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Sign in · Juniper CRM', description: 'Sign in to Juniper CRM.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Sign in">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Sign in</h1>
          </Stack>
        </template>
        <Section>
          <Card>
            <Island when="load" :component="LoginForm" />
          </Card>
        </Section>
      </Page>
    </Container>
  </div>
</template>
