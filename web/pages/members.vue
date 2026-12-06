<script setup vapor lang="ts">
import { useHead } from '@weft/ui'
import MembersScreen from '../components/MembersScreen.vue'

useHead({ title: 'Workspace members · Juniper CRM', description: 'Manage roles, invitations and ownership for this workspace.' })
</script>

<template>
  <Island when="load" :component="MembersScreen" />
</template>
