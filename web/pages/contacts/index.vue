<script setup vapor lang="ts">
// Contacts. The page is its screen, one island: the frame's sidebar toggle
// and its menu on a narrow screen run in the browser, and an island takes
// no slot, so the frame and what is inside it hydrate together.
import { useHead } from '@weft/ui'
import ContactsScreen from '../../components/ContactsScreen.vue'

useHead({ title: 'Contacts', description: 'The contacts the app keeps.' })
</script>

<template>
  <Island when="load" :component="ContactsScreen" />
</template>
