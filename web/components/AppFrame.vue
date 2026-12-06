<script setup vapor lang="ts">
// Frame around every signed-in screen (crm-ui v13): Juniper sidebar, workspace
// switcher, scoped search, notifications, help and account popover. Resolves
// the tab's workspace before mounting workspace-scoped content, and keys the
// content slot by workspace id so switching workspaces remounts cleanly.
import { computed, onMounted, ref } from 'vue'
import { requireSession, useSession, type NavItem } from '@weft/ui'
import '../styles/app.css'
import { formProblem } from '../answers.ts'
import { useAppearance } from '../theme.ts'
import { createWorkspace, openWorkspace, workspace, workspaceLoading, workspaceProblem } from '../workspace.ts'
import Launcher from './Launcher.vue'
import NotificationsMenu from './NotificationsMenu.vue'
import SessionBar from './SessionBar.vue'
import WorkspaceSwitcher from './WorkspaceSwitcher.vue'

const props = defineProps<{
  /** Current path highlighted in the sidebar. */
  current: string
  /** Account-level pages (/account, /users, /help) that work even with zero workspace memberships. */
  unscoped?: boolean
}>()

useAppearance()
const { session } = useSession()

const mounted = ref(false)
const createOpen = ref(false)
const createName = ref('')
const createProblem = ref('')
const creating = ref(false)

const canMakeWorkspace = computed(() => {
  const r = session.user?.role
  return r === 'owner' || r === 'administrator'
})

onMounted(async () => {
  const user = await requireSession()
  if (!user) return
  await openWorkspace()
  mounted.value = true
})

const items = computed<NavItem[]>(() =>
  [
    { label: 'Overview', to: '/', icon: 'layout-dashboard' },
    { label: 'Pipeline', to: '/pipeline', icon: 'kanban' },
    { label: 'Deals', to: '/deals', icon: 'handshake' },
    { label: 'Companies', to: '/companies', icon: 'building-2' },
    { label: 'Contacts', to: '/contacts', icon: 'contact' },
    { label: 'Activities', to: '/activities', icon: 'list-checks' },
    { label: 'Members', to: '/members', icon: 'users' },
    { label: 'Integrations', to: '/integrations', icon: 'plug' },
  ].map((item) => ({ ...item, active: item.to === props.current })),
)

async function submitFirstWorkspace() {
  const trimmed = createName.value.trim()
  if (!trimmed) {
    createProblem.value = 'Enter a workspace name.'
    return
  }
  creating.value = true
  createProblem.value = ''
  try {
    await createWorkspace(trimmed)
    createOpen.value = false
  } catch (e) {
    createProblem.value = formProblem(e).message
  } finally {
    creating.value = false
  }
}
</script>

<template>
  <div data-weft-surface="app">
    <AppShell :items="items" title="juniper" label="Workspace">
      <template #brand="{ collapsed }">
        <Link to="/" standalone class="crm-brand" :aria-label="collapsed ? 'Juniper CRM' : undefined">
          <span v-if="collapsed" class="weft-app-shell__initial" aria-hidden="true">j</span>
          <template v-else>
            <span>juniper</span>
            <small v-if="workspace" class="crm-brand__sub">{{ workspace.name }}</small>
          </template>
        </Link>
      </template>

      <template #header>
        <div class="crm-header-bar">
          <WorkspaceSwitcher />
          <Launcher />
        </div>
      </template>

      <template #actions>
        <NotificationsMenu />
        <Button to="/help" variant="ghost" tone="neutral" size="sm" icon="circle-help" aria-label="Help">
          <span class="crm-help-label">Help</span>
        </Button>
        <SessionBar />
      </template>

      <template v-if="unscoped">
        <slot v-if="mounted" />
        <Skeleton v-else height="14rem" />
      </template>
      <template v-else-if="!mounted || workspaceLoading">
        <Skeleton height="16rem" />
      </template>
      <div v-else-if="workspace" :key="workspace.id">
        <slot />
      </div>
      <Page v-else title="No workspace yet" description="Your account is signed in, and belongs to no workspace right now.">
        <Section>
          <EmptyState
            icon="building-2"
            title="No workspace membership"
            :description="workspaceProblem || 'Ask a workspace administrator to add your email, or create a workspace if your account permits it.'"
          >
            <template v-if="canMakeWorkspace" #actions>
              <Button label="New workspace" icon="plus" @click="createOpen = true" />
            </template>
          </EmptyState>
        </Section>
      </Page>
    </AppShell>

    <Dialog v-model:open="createOpen" title="New workspace" description="Create a workspace for a customer company.">
      <template #body>
        <Stack :gap="4">
          <Alert v-if="createProblem" tone="danger" :title="createProblem" />
          <FormField label="Workspace name" required>
            <Input v-model="createName" placeholder="Juniper Sales" />
          </FormField>
        </Stack>
      </template>
      <template #footer="{ close }">
        <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
        <Button label="Create workspace" :loading="creating" @click="submitFirstWorkspace" />
      </template>
    </Dialog>
  </div>
</template>
