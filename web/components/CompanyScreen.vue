<script setup vapor lang="ts">
// The screen of /companies/<id>, and its one island: the frame, and
// one company inside it, which CompanyView reads by the id in the address.
import AppFrame from './AppFrame.vue'
import CompanyView from './CompanyView.vue'
</script>

<template>
  <AppFrame current="/companies">
    <Page title="Company">
      <Section>
        <CompanyView />
      </Section>
    </Page>
  </AppFrame>
</template>
