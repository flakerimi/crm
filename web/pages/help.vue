<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import HelpScreen from '../components/HelpScreen.vue'

useHead({ title: 'Help · Juniper CRM', description: 'Workspace help, guides and keyboard shortcuts.' })
</script>

<template>
  <Island when="load" :component="HelpScreen" />
</template>
