<script setup vapor lang="ts">
// Settings screen (/settings, crm-ui v13): active workspace summary & rename
// form (for workspace administrator/owner), Light/Dark appearance switcher, and
// linked settings tiles (Profile, Workspace members, Integrations, Password),
// and the person's signed-in devices: their user tokens (docs/api-v1.md), each
// active one signed out from here.
import { computed, onMounted, ref, watch } from 'vue'
import { sessionEnded, useSession, wireTimeText } from '@weft/ui'
import { api, ApiError, type Token } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import { stateTone } from '../integrations-core.ts'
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

const devices = ref<Token[]>([])
const devicesLoading = ref(true)
const devicesProblem = ref('')
const devicesFeedback = ref('')
const signOutTarget = ref<Token | null>(null)

async function loadDevices() {
  devicesProblem.value = ''
  try {
    devices.value = await api.workspaces.tokens()
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) return void sessionEnded()
    devicesProblem.value = formProblem(e).message
  } finally {
    devicesLoading.value = false
  }
}

onMounted(() => {
  void loadDevices()
})

async function confirmSignOut() {
  const target = signOutTarget.value
  if (!target) return
  await api.workspaces.revokeToken(target.id)
  devicesFeedback.value = `Signed out ${target.name}; its token stops working at once.`
  signOutTarget.value = null
  await loadDevices()
}

const when = (v?: string | null) => (v ? wireTimeText(v, 'datetime') : 'never')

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

        <Section
          title="Signed-in devices"
          description="Phones and other devices that signed in with a user token. A read token only reads; each acts with your role in each workspace."
        >
          <Stack :gap="3">
            <Alert v-if="devicesFeedback" tone="success" :title="devicesFeedback" />
            <Alert v-if="devicesProblem" tone="danger" :title="devicesProblem" />
            <Skeleton v-if="devicesLoading" height="4rem" />
            <Stack v-else-if="devices.length > 0" :gap="2">
              <div v-for="d in devices" :key="d.id" class="crm-member-row">
                <Stack :gap="1">
                  <strong>{{ d.name }}</strong>
                  <span class="dash-meta">{{ d.prefix }}… · {{ d.access === 'read' ? 'reads only' : 'full access' }} · last used {{ when(d.seen_at) }} · expires {{ when(d.expires_at) }}</span>
                </Stack>
                <Stack direction="row" :gap="2" align="center">
                  <Badge :label="d.state" :tone="stateTone(d.state)" variant="soft" />
                  <Button
                    v-if="d.state === 'active'"
                    label="Sign out"
                    variant="ghost"
                    tone="danger"
                    size="sm"
                    :aria-label="`Sign out ${d.name}`"
                    @click="signOutTarget = d"
                  />
                </Stack>
              </div>
            </Stack>
            <EmptyState v-else icon="smartphone" title="No signed-in devices" description="A phone appears here once it signs in to the CRM." />
          </Stack>
        </Section>

        <ConfirmDialog
          :open="signOutTarget !== null"
          :title="signOutTarget ? `Sign out ${signOutTarget.name}?` : 'Sign out the device?'"
          description="Its next request is refused, and it must sign in again."
          confirm-label="Sign out"
          tone="danger"
          :on-confirm="confirmSignOut"
          :on-error="(e) => { devicesProblem = formProblem(e).message }"
          @update:open="(v) => { if (!v) signOutTarget = null }"
        />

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
