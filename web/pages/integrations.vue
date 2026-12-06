<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import IntegrationsScreen from '../components/IntegrationsScreen.vue'

useHead({ title: 'Integrations · Juniper CRM', description: 'API credentials and webhook deliveries.' })
</script>

<template>
  <Island when="load" :component="IntegrationsScreen" />
</template>
