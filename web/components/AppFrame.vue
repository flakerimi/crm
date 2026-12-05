<script setup vapor lang="ts">
// The frame round every signed-in page: the sidebar with the app's pages
// and, at the top, who is signed in. Its sidebar toggle and, on a narrow
// screen, its menu run in the browser, and an island takes no slot: so a
// page draws the frame and what is inside it in one component, its screen
// (DashboardScreen.vue is the front page's), and makes that its island.
// Add a page to `items` when you add one to web/pages. The frame brings the
// app's stylesheet (web/styles/app.css) and, in its header, the search.
import { onMounted, ref } from 'vue'
import type { NavItem } from '@weft/ui'
import '../styles/app.css'
import Launcher from './Launcher.vue'
import SessionBar from './SessionBar.vue'
import { openWorkspace, workspace, workspaceProblem } from '../workspace.ts'

const props = defineProps<{
  /** The address of the page being drawn, which the sidebar marks. */
  current: string
  /** A page of the account, not of a workspace (Account, Users): drawn without one. */
  unscoped?: boolean
}>()

// A workspace's page is drawn once the tab knows its workspace, so every
// call its content makes is scoped to it (web/workspace.ts).
const ready = ref(props.unscoped === true)
onMounted(async () => {
  if (!props.unscoped) ready.value = (await openWorkspace()) !== null
})

const items: NavItem[] = [
  { label: 'Dashboard', to: '/', icon: 'layout-dashboard' },
  { label: 'Companies', to: '/companies', icon: 'building-2' },
  { label: 'Contacts', to: '/contacts', icon: 'contact' },
  { label: 'Pipeline', to: '/pipeline', icon: 'kanban' },
  { label: 'Deals', to: '/deals', icon: 'handshake' },
  { label: 'Activities', to: '/activities', icon: 'list-checks' },
  { label: 'Users', to: '/users', icon: 'users' },
  { label: 'Account', to: '/account', icon: 'user' },
].map((item) => ({ ...item, active: item.to === props.current }))
</script>

<template>
  <div data-weft-surface="app">
    <AppShell :items="items" :title="workspace ? `CRM · ${workspace.name}` : 'CRM'">
      <template #header><Launcher /></template>
      <template #actions><Island when="load" :component="SessionBar" /></template>
      <Alert v-if="!unscoped && workspaceProblem" tone="warning" :title="workspaceProblem" />
      <slot v-if="ready" />
    </AppShell>
  </div>
</template>
