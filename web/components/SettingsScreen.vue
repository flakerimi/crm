<script setup vapor lang="ts">
// Settings screen (/settings, crm-ui v13): active workspace summary & rename
// form (for workspace administrator/owner), Light/Dark appearance switcher, and
// linked settings tiles (Profile, Workspace members, Integrations, Password).
import { computed, ref, watch } from 'vue'
import { useSession } from '@weft/ui'
import { formProblem } from '../answers.ts'
import { useAppearance, type ColorScheme } from '../theme.ts'
import { useWorkspace } from '../workspace.ts'
import AppFrame from './AppFrame.vue'

const { session } = useSession()
const { workspace, can, rename } = useWorkspace()
const { scheme, setScheme } = useAppearance()

const canRename = computed(() => can('renameWorkspace') && workspace.value !== null)
const canUsers = computed(() => Boolean(session.user?.permissions?.includes('users:read') || session.user?.role === 'owner'))

const workspaceName = ref(workspace.value?.name ?? '')
const savingName = ref(false)
const nameSaved = ref('')
const nameProblem = ref('')

watch(
  () => workspace.value?.name,
  (next) => {
    workspaceName.value = next ?? ''
  },
  { immediate: true },
)

const schemeChoices = [
  { label: 'Light', value: 'light' },
  { label: 'Dark', value: 'dark' },
]

function onSchemeChange(val: string | number | null) {
  if (val === 'light' || val === 'dark') setScheme(val as ColorScheme)
}

function roleLabel(r: string | undefined): string {
  return r ? r.charAt(0).toUpperCase() + r.slice(1) : ''
}

async function saveWorkspaceName() {
  const ws = workspace.value
  if (!ws) return
  const trimmed = workspaceName.value.trim()
  if (!trimmed) {
    nameProblem.value = 'Enter a workspace name.'
    return
  }
  savingName.value = true
  nameProblem.value = ''
  nameSaved.value = ''
  try {
    await rename(ws.id, trimmed)
    nameSaved.value = 'Saved.'
  } catch (e) {
    nameProblem.value = formProblem(e).message
  } finally {
    savingName.value = false
  }
}
</script>

<template>
  <AppFrame current="/settings" unscoped>
    <Page title="Settings">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1 class="weft-page__title">Settings</h1>
          <p class="crm-eyebrow">
            <template v-if="workspace">{{ workspace.name }} · {{ roleLabel(workspace.role) }}</template>
            <template v-else>{{ session.user?.email ?? 'Account settings' }}</template>
          </p>
        </Stack>
      </template>

      <Stack :gap="6">
        <Section title="Workspace &amp; appearance">
          <Stack :gap="4">
            <Card v-if="workspace && canRename">
              <template #header>Workspace name</template>
              <Stack :gap="3">
                <Alert v-if="nameProblem" tone="danger" :title="nameProblem" />
                <FormField label="Name">
                  <Input v-model="workspaceName" />
                </FormField>
                <Stack direction="row" :gap="3" align="center">
                  <Button label="Save workspace name" :loading="savingName" @click="saveWorkspaceName" />
                  <span v-if="nameSaved" role="status" class="dash-meta">{{ nameSaved }}</span>
                </Stack>
              </Stack>
            </Card>

            <Card>
              <template #header>Appearance</template>
              <RadioGroup
                :model-value="scheme"
                legend="Color scheme"
                orientation="horizontal"
                :items="schemeChoices"
                @update:model-value="onSchemeChange"
              />
            </Card>
          </Stack>
        </Section>

        <Section title="Sections">
          <div class="crm-record-grid">
            <div class="crm-record-card">
              <Link to="/account" class="dash-name">Profile</Link>
              <span class="dash-meta">{{ session.user?.name || session.user?.email || 'Name and sessions' }}</span>
            </div>
            <div class="crm-record-card">
              <Link to="/members" class="dash-name">Workspace members</Link>
              <span class="dash-meta">Roles, invitations and ownership</span>
            </div>
            <div class="crm-record-card">
              <Link to="/integrations" class="dash-name">Integrations</Link>
              <span class="dash-meta">Credentials and webhook deliveries</span>
            </div>
            <div class="crm-record-card">
              <Link to="/account" class="dash-name">Change password</Link>
              <span class="dash-meta">Account access and sessions</span>
            </div>
            <div v-if="canUsers" class="crm-record-card">
              <Link to="/users" class="dash-name">Instance users</Link>
              <span class="dash-meta">App-wide accounts and roles</span>
            </div>
          </div>
        </Section>
      </Stack>
    </Page>
  </AppFrame>
</template>
