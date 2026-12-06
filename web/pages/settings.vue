<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import SettingsScreen from '../components/SettingsScreen.vue'

useHead({ title: 'Settings · Juniper CRM', description: 'Workspace settings, appearance and account navigation.' })
</script>

<template>
  <Island when="load" :component="SettingsScreen" />
</template>
