<script setup vapor lang="ts">
// Integrations screen (/integrations, crm-ui v13, docs/ui.md): an administrator
// or owner of the tab's workspace manages its integration credentials
// (docs/api-v1.md), its webhooks and their deliveries (docs/webhooks.md), and
// reads its audit. A secret is shown once, when it is made. The logic that
// needs no client is in web/integrations-core.ts.
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { wireTimeText } from '@weft/ui'
import { api, type AuditEntry, type Credential, type Delivery, type Webhook } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import {
  canManageIntegrations,
  canReplay,
  credentialActionItems,
  deliveryFilter,
  deliveryStates,
  deliveryTone,
  stateTone,
  webhookActionItems,
  webhookResourceItems,
  webhookURLProblem,
} from '../integrations-core.ts'
import { handleWorkspaceError, useWorkspace, workspaceEpoch } from '../workspace.ts'
import AppFrame from './AppFrame.vue'

const { workspace, role } = useWorkspace()
const manages = computed(() => canManageIntegrations(role.value))

const loading = ref(true)
const problem = ref('')
const feedback = ref('')
const keysEnabled = ref(false)

const credentials = ref<Credential[]>([])
const webhooks = ref<Webhook[]>([])
const audit = ref<AuditEntry[]>([])
const auditTotal = ref(0)
const auditPage = ref(1)
const perPage = 20

// A secret answered by the server, shown once.
const secret = ref<{ title: string; value: string } | null>(null)
const copied = ref(false)

function failed(e: unknown, into = problem) {
  if (!handleWorkspaceError(e)) into.value = formProblem(e).message
}

async function load(quiet = false) {
  const ws = workspace.value
  if (!ws) {
    loading.value = false
    return
  }
  const epoch = workspaceEpoch.value
  if (!quiet) loading.value = true
  problem.value = ''
  try {
    const settings = await api.auth.settings()
    if (epoch !== workspaceEpoch.value) return
    keysEnabled.value = settings.api_keys
    if (manages.value) {
      const [c, w] = await Promise.all([api.workspaces.credentials(ws.id), api.workspaces.webhooks(ws.id)])
      if (epoch !== workspaceEpoch.value) return
      credentials.value = c
      webhooks.value = w
      await loadAudit()
    }
  } catch (e) {
    if (epoch === workspaceEpoch.value) failed(e)
  } finally {
    if (epoch === workspaceEpoch.value) loading.value = false
  }
}

async function loadAudit() {
  const ws = workspace.value
  if (!ws) return
  const l = await api.workspaces.audit(ws.id, { page: auditPage.value, per_page: perPage })
  audit.value = l.items
  auditTotal.value = l.total
}

watch(auditPage, () => void loadAudit().catch((e) => failed(e)))

onMounted(() => {
  void load()
})

async function copySecret() {
  if (!secret.value) return
  await navigator.clipboard.writeText(secret.value.value)
  copied.value = true
}

function showSecret(title: string, value: string) {
  copied.value = false
  secret.value = { title, value }
}

// Credentials.
const credentialOpen = ref(false)
const credentialBusy = ref(false)
const credentialProblem = ref('')
const credentialFields = ref<Record<string, string>>({})
const credentialDraft = reactive<{ name: string; actions: (string | number)[]; days: number | null }>({ name: '', actions: [], days: 90 })
const revokeTarget = ref<Credential | null>(null)

function openCredential() {
  Object.assign(credentialDraft, { name: '', actions: [], days: 90 })
  credentialProblem.value = ''
  credentialFields.value = {}
  credentialOpen.value = true
}

async function submitCredential() {
  const ws = workspace.value
  if (!ws) return
  credentialBusy.value = true
  credentialProblem.value = ''
  credentialFields.value = {}
  try {
    const made = await api.workspaces.createCredential(ws.id, {
      name: credentialDraft.name.trim(),
      actions: credentialDraft.actions.map(String),
      days: credentialDraft.days ?? 0,
    })
    credentialOpen.value = false
    showSecret(`The secret of the credential ${made.name}`, made.secret)
    await load(true)
  } catch (e) {
    if (!handleWorkspaceError(e)) {
      const p = formProblem(e)
      credentialFields.value = p.fields
      credentialProblem.value = p.message
    }
  } finally {
    credentialBusy.value = false
  }
}

async function confirmRevokeCredential() {
  const ws = workspace.value
  const target = revokeTarget.value
  if (!ws || !target) return
  await api.workspaces.revokeCredential(ws.id, target.id)
  feedback.value = `Revoked the credential ${target.name}; it stops working at once.`
  revokeTarget.value = null
  await load(true)
}

// Webhooks.
const webhookOpen = ref(false)
const webhookBusy = ref(false)
const webhookProblem = ref('')
const webhookFields = ref<Record<string, string>>({})
const webhookDraft = reactive<{ url: string; resources: (string | number)[]; actions: (string | number)[] }>({
  url: '',
  resources: ['deals'],
  actions: ['created', 'updated', 'deleted'],
})
const rotateTarget = ref<Webhook | null>(null)
const removeTarget = ref<Webhook | null>(null)
const switching = ref<number | null>(null)

function openWebhook() {
  Object.assign(webhookDraft, { url: '', resources: ['deals'], actions: ['created', 'updated', 'deleted'] })
  webhookProblem.value = ''
  webhookFields.value = {}
  webhookOpen.value = true
}

async function submitWebhook() {
  const ws = workspace.value
  if (!ws) return
  const urlProblem = webhookURLProblem(webhookDraft.url)
  if (urlProblem) {
    webhookFields.value = { url: urlProblem }
    return
  }
  webhookBusy.value = true
  webhookProblem.value = ''
  webhookFields.value = {}
  try {
    const made = await api.workspaces.createWebhook(ws.id, {
      url: webhookDraft.url.trim(),
      resources: webhookDraft.resources.map(String),
      actions: webhookDraft.actions.map(String),
    })
    webhookOpen.value = false
    showSecret(`The signing secret of the webhook to ${made.url}`, made.secret)
    await load(true)
  } catch (e) {
    if (!handleWorkspaceError(e)) {
      const p = formProblem(e)
      webhookFields.value = p.fields
      webhookProblem.value = p.message
    }
  } finally {
    webhookBusy.value = false
  }
}

async function setActive(h: Webhook, active: boolean) {
  const ws = workspace.value
  if (!ws) return
  switching.value = h.id
  problem.value = ''
  try {
    await api.workspaces.updateWebhook(ws.id, h.id, { active })
    feedback.value = active ? `Resumed the webhook to ${h.url}.` : `Paused the webhook to ${h.url}; changes meanwhile get no delivery.`
    await load(true)
  } catch (e) {
    failed(e)
  } finally {
    switching.value = null
  }
}

async function confirmRotate() {
  const ws = workspace.value
  const target = rotateTarget.value
  if (!ws || !target) return
  const rotated = await api.workspaces.rotateWebhookSecret(ws.id, target.id)
  rotateTarget.value = null
  showSecret(`The new signing secret of the webhook to ${rotated.url}`, rotated.secret)
}

async function confirmRemove() {
  const ws = workspace.value
  const target = removeTarget.value
  if (!ws || !target) return
  await api.workspaces.removeWebhook(ws.id, target.id)
  feedback.value = `Removed the webhook to ${target.url}.`
  if (shown.value?.id === target.id) shown.value = null
  removeTarget.value = null
  await load(true)
}

// One webhook's deliveries.
const shown = ref<Webhook | null>(null)
const deliveries = ref<Delivery[]>([])
const deliveriesTotal = ref(0)
const deliveriesPage = ref(1)
const deliveriesState = ref('all')
const deliveriesLoading = ref(false)
const replaying = ref<number | null>(null)

async function loadDeliveries() {
  const ws = workspace.value
  const h = shown.value
  if (!ws || !h) return
  deliveriesLoading.value = true
  try {
    const l = await api.workspaces.webhookDeliveries(ws.id, h.id, {
      page: deliveriesPage.value,
      per_page: perPage,
      filter: deliveryFilter(deliveriesState.value),
    })
    deliveries.value = l.items
    deliveriesTotal.value = l.total
  } catch (e) {
    failed(e)
  } finally {
    deliveriesLoading.value = false
  }
}

function showDeliveries(h: Webhook) {
  shown.value = h
  deliveriesPage.value = 1
  deliveriesState.value = 'all'
  void loadDeliveries()
}

watch([deliveriesPage, deliveriesState], () => void loadDeliveries())

async function replay(d: Delivery) {
  const ws = workspace.value
  const h = shown.value
  if (!ws || !h) return
  replaying.value = d.id
  problem.value = ''
  try {
    await api.workspaces.replayDelivery(ws.id, h.id, d.id)
    feedback.value = `Replaying ${d.event.type} ${d.event.record_id} with its event id ${d.event.id}.`
    await loadDeliveries()
  } catch (e) {
    failed(e)
  } finally {
    replaying.value = null
  }
}

// Texts with an address in them live here: vue-tsc misreads "//" in a template.
const text = {
  emptyWebhooks: 'Add an https:// address to hear of every change of the records you choose.',
  addressHint: 'https:// only; an address on a private network is refused when it is sent to.',
  addressExample: 'https://hooks.example.com/crm',
}

const when = (v?: string | null) => (v ? wireTimeText(v, 'datetime') : 'never')
const title = (s: string) => (s ? s.charAt(0).toUpperCase() + s.slice(1) : '')
</script>

<template>
  <AppFrame current="/integrations">
    <Page title="Integrations">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1 class="weft-page__title">Integrations</h1>
          <p v-if="workspace" class="crm-eyebrow">{{ workspace.name }} · Credentials, webhooks and the audit</p>
        </Stack>
      </template>

      <template v-if="manages" #actions>
        <Stack direction="row" :gap="2" wrap>
          <Button label="New credential" icon="key-round" size="sm" @click="openCredential" />
          <Button label="New webhook" icon="webhook" variant="outline" tone="neutral" size="sm" @click="openWebhook" />
        </Stack>
      </template>

      <Stack :gap="6">
        <Alert v-if="feedback" tone="success" :title="feedback" />
        <Alert v-if="problem" tone="danger" :title="problem" />

        <Card v-if="secret">
          <Stack :gap="3">
            <Alert tone="warning" :title="secret.title" description="Copy it now: it is not shown again. Keep it where your integration keeps its other secrets." />
            <FormField label="Secret">
              <Input :model-value="secret.value" readonly>
                <template #trailing>
                  <Button :label="copied ? 'Copied' : 'Copy'" size="sm" variant="ghost" tone="neutral" @click="copySecret" />
                </template>
              </Input>
            </FormField>
            <Stack direction="row" justify="end">
              <Button label="Done" variant="outline" tone="neutral" size="sm" @click="secret = null" />
            </Stack>
          </Stack>
        </Card>

        <Skeleton v-if="loading" height="10rem" />

        <template v-else>
          <Alert
            v-if="!manages"
            tone="neutral"
            title="An administrator or owner of this workspace manages its integrations."
            :description="`Your role in ${workspace?.name ?? 'this workspace'} is ${title(workspace?.role ?? '')}.`"
          />

          <template v-if="manages">
            <Section
              title="Integration credentials"
              description="A program's access to this workspace alone, to the actions it is given. Revoked or expired, it stops at once."
            >
              <Stack v-if="credentials.length > 0" :gap="2">
                <div v-for="cred in credentials" :key="cred.id" class="crm-member-row">
                  <Stack :gap="1">
                    <strong>{{ cred.name }}</strong>
                    <span class="dash-meta">{{ cred.prefix }}… · {{ cred.actions.join(', ') }}</span>
                    <span class="dash-meta">
                      by {{ cred.created_by || 'a removed account' }} · last used {{ when(cred.seen_at) }} · expires {{ when(cred.expires_at) }}
                      <template v-if="cred.revoked_at"> · revoked by {{ cred.revoked_by || 'a removed account' }} {{ when(cred.revoked_at) }}</template>
                    </span>
                  </Stack>
                  <Stack direction="row" :gap="2" align="center">
                    <Badge :label="cred.state" :tone="stateTone(cred.state)" variant="soft" />
                    <Button
                      v-if="cred.state === 'active'"
                      label="Revoke"
                      variant="ghost"
                      tone="danger"
                      size="sm"
                      :aria-label="`Revoke ${cred.name}`"
                      @click="revokeTarget = cred"
                    />
                  </Stack>
                </div>
              </Stack>
              <EmptyState
                v-else
                icon="key-round"
                title="No integration credentials"
                description="Make one for each program that reads or changes this workspace's records."
              >
                <template #actions>
                  <Button label="New credential" @click="openCredential" />
                </template>
              </EmptyState>
            </Section>

            <Section
              title="Webhooks"
              description="Signed notifications of this workspace's changes, kept until your address answers."
            >
              <Stack v-if="webhooks.length > 0" :gap="2">
                <div v-for="hook in webhooks" :key="hook.id" class="crm-member-row">
                  <Stack :gap="1">
                    <strong>{{ hook.url }}</strong>
                    <span class="dash-meta">{{ hook.resources.join(', ') }} · {{ hook.actions.join(', ') }} · by {{ hook.created_by || 'a removed account' }}</span>
                  </Stack>
                  <Stack direction="row" :gap="2" align="center" wrap>
                    <Badge v-if="hook.failing > 0" :label="`${hook.failing} failed`" tone="danger" variant="soft" />
                    <Switch
                      :model-value="hook.active"
                      :label="hook.active ? 'Active' : 'Paused'"
                      :loading="switching === hook.id"
                      @update:model-value="(v) => setActive(hook, v)"
                    />
                    <Button label="Deliveries" variant="outline" tone="neutral" size="sm" @click="showDeliveries(hook)" />
                    <Button label="Replace secret" variant="ghost" tone="neutral" size="sm" @click="rotateTarget = hook" />
                    <Button label="Remove" icon="trash" variant="ghost" tone="danger" size="sm" :aria-label="`Remove the webhook to ${hook.url}`" @click="removeTarget = hook" />
                  </Stack>
                </div>
              </Stack>
              <EmptyState
                v-else
                icon="webhook"
                title="No webhooks"
                :description="text.emptyWebhooks"
              >
                <template #actions>
                  <Button label="New webhook" @click="openWebhook" />
                </template>
              </EmptyState>
            </Section>

            <Section
              v-if="shown"
              :title="`Deliveries to ${shown.url}`"
              description="Newest first. A replay sends the same event id again, to the address the delivery was made for."
            >
              <template #actions>
                <Stack direction="row" :gap="2" align="center">
                  <Select v-model="deliveriesState" :items="deliveryStates" aria-label="Deliveries in the state" />
                  <Button label="Close" variant="ghost" tone="neutral" size="sm" @click="shown = null" />
                </Stack>
              </template>
              <Skeleton v-if="deliveriesLoading && deliveries.length === 0" height="6rem" />
              <Stack v-else-if="deliveries.length > 0" :gap="2">
                <div v-for="d in deliveries" :key="d.id" class="crm-member-row">
                  <Stack :gap="1">
                    <strong>{{ d.event.type }} {{ d.event.record_id }}</strong>
                    <span class="dash-meta">{{ d.event.id }} · {{ d.url }} · {{ when(d.event.occurred_at) }}</span>
                    <span class="dash-meta">
                      {{ d.attempts }} {{ d.attempts === 1 ? 'attempt' : 'attempts' }}
                      <template v-if="d.last_status"> · last answer {{ d.last_status }}</template>
                      <template v-if="d.last_error"> · {{ d.last_error }}</template>
                      <template v-if="d.delivered_at"> · delivered {{ when(d.delivered_at) }}</template>
                      <template v-else-if="d.state === 'pending'"> · next attempt {{ when(d.next_at) }}</template>
                    </span>
                  </Stack>
                  <Stack direction="row" :gap="2" align="center">
                    <Badge :label="d.state" :tone="deliveryTone(d.state)" variant="soft" />
                    <Button
                      v-if="canReplay(d)"
                      label="Replay"
                      variant="outline"
                      tone="neutral"
                      size="sm"
                      :loading="replaying === d.id"
                      @click="replay(d)"
                    />
                  </Stack>
                </div>
                <Pagination v-if="deliveriesTotal > perPage" v-model:page="deliveriesPage" :total="deliveriesTotal" :items-per-page="perPage" />
              </Stack>
              <EmptyState v-else icon="inbox" title="No deliveries" description="A change this webhook chose makes one." />
            </Section>

            <Section title="Audit" description="Every change of this workspace's credentials and webhooks, and every delivery that failed for good. No entry holds a secret.">
              <Stack v-if="audit.length > 0" :gap="2">
                <div v-for="e in audit" :key="e.id" class="crm-member-row">
                  <Stack :gap="1">
                    <strong>{{ e.action }}</strong>
                    <span class="dash-meta">{{ e.target }}</span>
                  </Stack>
                  <span class="dash-meta">{{ e.actor }} · {{ when(e.at) }}</span>
                </div>
                <Pagination v-if="auditTotal > perPage" v-model:page="auditPage" :total="auditTotal" :items-per-page="perPage" />
              </Stack>
              <EmptyState v-else icon="scroll-text" title="Nothing recorded yet" />
            </Section>
          </template>

          <Section v-if="keysEnabled" title="Your API keys" description="Warp keys act as you, capped at their role, and are kept on your account.">
            <Button to="/account" label="Manage your keys" variant="outline" tone="neutral" size="sm" />
          </Section>
        </template>

        <Dialog
          v-model:open="credentialOpen"
          title="New credential"
          :description="`A secret for one program, reaching ${workspace?.name ?? 'this workspace'} alone, with only the actions you tick.`"
        >
          <template #body>
            <Stack :gap="4">
              <Alert v-if="credentialProblem" tone="danger" :title="credentialProblem" />
              <FormField label="Name" required :error="credentialFields.name" description="The program it is for, such as Accounting sync.">
                <Input v-model="credentialDraft.name" />
              </FormField>
              <FormField label="Actions" required :error="credentialFields.actions">
                <CheckboxGroup v-model="credentialDraft.actions" :items="credentialActionItems()" orientation="horizontal" />
              </FormField>
              <FormField label="Lasts, in days" :error="credentialFields.days" description="1 to 365; 0 is 90.">
                <InputNumber v-model="credentialDraft.days" :min="0" :max="365" />
              </FormField>
            </Stack>
          </template>
          <template #footer="{ close }">
            <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
            <Button label="Make credential" :loading="credentialBusy" @click="submitCredential" />
          </template>
        </Dialog>

        <Dialog v-model:open="webhookOpen" title="New webhook" description="Each change you choose is posted to this address, signed with a secret you are shown once.">
          <template #body>
            <Stack :gap="4">
              <Alert v-if="webhookProblem" tone="danger" :title="webhookProblem" />
              <FormField label="Address" required :error="webhookFields.url" :description="text.addressHint">
                <Input v-model="webhookDraft.url" type="url" :placeholder="text.addressExample" />
              </FormField>
              <FormField label="Records" required :error="webhookFields.resources">
                <CheckboxGroup v-model="webhookDraft.resources" :items="webhookResourceItems()" orientation="horizontal" />
              </FormField>
              <FormField label="Changes" required :error="webhookFields.actions">
                <CheckboxGroup v-model="webhookDraft.actions" :items="webhookActionItems()" orientation="horizontal" />
              </FormField>
            </Stack>
          </template>
          <template #footer="{ close }">
            <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
            <Button label="Add webhook" :loading="webhookBusy" @click="submitWebhook" />
          </template>
        </Dialog>

        <ConfirmDialog
          :open="revokeTarget !== null"
          :title="revokeTarget ? `Revoke ${revokeTarget.name}?` : 'Revoke the credential?'"
          description="The program using it is refused from its next request. This cannot be undone; make a new credential instead."
          confirm-label="Revoke"
          tone="danger"
          :on-confirm="confirmRevokeCredential"
          :on-error="(e) => failed(e)"
          @update:open="(v) => { if (!v) revokeTarget = null }"
        />

        <ConfirmDialog
          :open="rotateTarget !== null"
          title="Replace the signing secret?"
          description="The old secret signs nothing from now on: give the new one to your receiver before its next delivery."
          confirm-label="Replace secret"
          tone="danger"
          :on-confirm="confirmRotate"
          :on-error="(e) => failed(e)"
          @update:open="(v) => { if (!v) rotateTarget = null }"
        />

        <ConfirmDialog
          :open="removeTarget !== null"
          :title="removeTarget ? `Remove the webhook to ${removeTarget.url}?` : 'Remove the webhook?'"
          description="Its deliveries not yet made are cancelled, and it gets no more."
          confirm-label="Remove"
          tone="danger"
          :on-confirm="confirmRemove"
          :on-error="(e) => failed(e)"
          @update:open="(v) => { if (!v) removeTarget = null }"
        />
      </Stack>
    </Page>
  </AppFrame>
</template>
