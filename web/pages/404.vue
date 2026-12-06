<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Page not found · Juniper CRM', description: 'Nothing lives at this address.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Page not found">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Page not found</h1>
            <p class="crm-eyebrow">Nothing lives at this address.</p>
          </Stack>
        </template>
        <Section>
          <Button to="/" label="Return to overview" variant="outline" tone="neutral" />
        </Section>
      </Page>
    </Container>
  </div>
</template>
