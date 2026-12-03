<script setup vapor lang="ts">
// The screen of /contacts/<id>, and its one island: the frame, and
// one contact inside it, which ContactView reads by the id in the address.
import AppFrame from './AppFrame.vue'
import ContactView from './ContactView.vue'
</script>

<template>
  <AppFrame current="/contacts">
    <Page title="Contact">
      <Section>
        <ContactView />
      </Section>
    </Page>
  </AppFrame>
</template>
