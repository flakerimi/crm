<script setup vapor lang="ts">
// Integrations screen (/integrations, crm-ui v13): renders API credentials and
// Webhook deliveries sections honestly with zero fake records or no-op buttons.
// Shows real personal API keys when API_KEYS=on, and clear empty states for
// workspace integration credentials and webhook deliveries until crm-api-v1 and
// crm-webhooks land.
import { onMounted, ref } from 'vue'
import { wireTimeText, type TableColumn } from '@weft/ui'
import { api, type APIKey } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import { handleWorkspaceError, useWorkspace, workspaceEpoch } from '../workspace.ts'
import AppFrame from './AppFrame.vue'

const { workspace } = useWorkspace()

const loading = ref(true)
const keysEnabled = ref(false)
const keys = ref<APIKey[]>([])
const problem = ref('')

const keyColumns: TableColumn<APIKey>[] = [
  { key: 'name', label: 'Name', rowHeader: true },
  { key: 'prefix', label: 'Starts' },
  { key: 'role', label: 'Role' },
  { key: 'seen_at', label: 'Last used', format: (v) => (v ? wireTimeText(v, 'datetime') : 'Never') },
  { key: 'expires_at', label: 'Expires', format: (v) => wireTimeText(v, 'datetime') },
]

async function load() {
  const epoch = workspaceEpoch.value
  loading.value = true
  problem.value = ''
  try {
    const settings = await api.auth.settings()
    if (epoch !== workspaceEpoch.value) return
    keysEnabled.value = settings.api_keys
    if (settings.api_keys) {
      keys.value = await api.auth.keys()
    } else {
      keys.value = []
    }
  } catch (e) {
    if (epoch !== workspaceEpoch.value) return
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  } finally {
    if (epoch === workspaceEpoch.value) loading.value = false
  }
}

onMounted(() => {
  void load()
})
</script>

<template>
  <AppFrame current="/integrations">
    <Page title="Integrations">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1 class="weft-page__title">Integrations</h1>
          <p v-if="workspace" class="crm-eyebrow">{{ workspace.name }} · API credentials and webhook deliveries</p>
        </Stack>
      </template>

      <Stack :gap="6">
        <Alert v-if="problem" tone="danger" :title="problem" />
        <Skeleton v-if="loading" height="8rem" />

        <template v-else>
          <Section
            title="API credentials"
            description="Authenticate scripts and services against the CRM API."
          >
            <template v-if="keysEnabled" #actions>
              <Button to="/account" label="Manage personal keys" variant="outline" tone="neutral" size="sm" />
            </template>

            <Stack v-if="keysEnabled && keys.length > 0" :gap="3">
              <Table :columns="keyColumns" :rows="keys" caption="API keys" hide-caption empty="No API keys." />
            </Stack>
            <EmptyState
              v-else-if="keysEnabled"
              icon="key-round"
              title="No API keys yet"
              description="Create or revoke personal API keys from your account page."
            >
              <template #actions>
                <Button to="/account" label="Open account keys" variant="outline" tone="neutral" />
              </template>
            </EmptyState>
            <EmptyState
              v-else
              icon="plug"
              title="No workspace API credentials configured"
              description="Workspace-scoped integration credentials are not active on this server yet."
            />
          </Section>

          <Section
            title="Webhook deliveries"
            description="Signed outbound event deliveries and retry history for this workspace."
          >
            <EmptyState
              icon="webhook"
              title="No webhook subscriptions yet"
              description="Outbound webhook endpoints and delivery logs for this workspace will appear here once configured."
            />
          </Section>
        </template>
      </Stack>
    </Page>
  </AppFrame>
</template>
