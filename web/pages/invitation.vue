<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import '../styles/app.css'
import InvitationForm from '../components/InvitationForm.vue'
import { useAppearance } from '../theme.ts'

useAppearance()
useHead({ title: 'Accept invitation · Juniper CRM', description: 'Join a workspace on Juniper CRM.' })
</script>

<template>
  <div data-weft-surface="app" class="crm-access">
    <Container style="--weft-page-max: 30rem">
      <Page title="Accept invitation">
        <template #header>
          <Stack :gap="1">
            <span class="crm-brand">juniper</span>
            <h1 class="weft-page__title">Accept invitation</h1>
          </Stack>
        </template>
        <Section>
          <Card>
            <Island when="load" :component="InvitationForm" />
          </Card>
        </Section>
      </Page>
    </Container>
  </div>
</template>
