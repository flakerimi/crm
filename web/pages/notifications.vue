<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import NotificationsScreen from '../components/NotificationsScreen.vue'

useHead({ title: 'Notifications · Juniper CRM', description: 'Follow-ups due and live workspace updates.' })
</script>

<template>
  <Island when="load" :component="NotificationsScreen" />
</template>
