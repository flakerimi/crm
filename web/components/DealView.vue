<script setup vapor lang="ts">
// Linked deal detail view (/deals/[id], crm-ui v13): three-card facts (Deal
// value, interactive Stage selector or badge, clickable Company & Contact;
// unknown historical won_at left unshown), deal activities, and Log activity.
import { computed, onMounted, ref } from 'vue'
import { entityProblem, useDateFields, useParams, wireTimeText, type EntityFieldConfig } from '@weft/ui'
import { api, ApiError, schema, type Activity, type Deal } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'
import LogActivityDialog from './LogActivityDialog.vue'

useDateFields()

const record = ref<Deal | null>(null)
const activities = ref<Activity[]>([])
const companiesOptions = ref<{ label: string; value: number }[]>([])
const contactsOptions = ref<{ label: string; value: number }[]>([])
const missing = ref(false)
const problem = ref('')
const loading = ref(true)

const editOpen = ref(false)
const deleteOpen = ref(false)

const canEdit = computed(() => canInWorkspace('edit'))
const canDelete = computed(() => canInWorkspace('delete'))

const stageItems: { label: string; value: Deal['stage'] }[] = [
  { label: 'Lead', value: 'lead' },
  { label: 'Qualified', value: 'qualified' },
  { label: 'Proposal', value: 'proposal' },
  { label: 'Won', value: 'won' },
  { label: 'Lost', value: 'lost' },
]

function stageLabel(stage: string): string {
  return stageItems.find((s) => s.value === stage)?.label ?? stage
}

function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

const money = (v: number | null | undefined) =>
  v == null ? '€0' : v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })

const dealFields = computed<EntityFieldConfig[]>(() => [
  { name: 'title', label: 'Title' },
  { name: 'amount', label: 'Amount' },
  { name: 'stage', label: 'Stage' },
  { name: 'close_date', label: 'Close date' },
  { name: 'company_id', label: 'Company', control: 'select', items: companiesOptions.value },
  { name: 'contact_id', label: 'Contact', control: 'select', items: contactsOptions.value },
  { name: 'notes', label: 'Notes', control: 'textarea' },
])

async function load(quiet = false) {
  const id = idOf(useParams('/deals/:id').id)
  if (id === null) {
    missing.value = true
    loading.value = false
    return
  }
  const epoch = workspaceEpoch.value
  if (!quiet) loading.value = true
  problem.value = ''
  try {
    const [dl, acts, coOpts, ctOpts] = await Promise.all([
      api.deals.show(id),
      api.activities.list({ per_page: 50, filter: { deal_id: String(id) } }),
      workspaceChoices(() => api.companies.all()),
      workspaceChoices(() => api.contacts.all()),
    ])
    if (epoch !== workspaceEpoch.value) return
    record.value = dl
    activities.value = acts.items
    companiesOptions.value = coOpts
    contactsOptions.value = ctOpts
    missing.value = false
  } catch (e) {
    if (epoch !== workspaceEpoch.value) return
    if (handleWorkspaceError(e)) return
    if (e instanceof ApiError && e.status === 404) missing.value = true
    else problem.value = entityProblem(e, new Set()).message
  } finally {
    if (epoch === workspaceEpoch.value) loading.value = false
  }
}

onMounted(() => {
  void load()
})

useWorkspaceLive(['deals', 'companies', 'contacts', 'activities'], () => {
  void load(true)
})

async function changeStage(next: unknown) {
  if (!record.value || typeof next !== 'string' || next === record.value.stage) return
  problem.value = ''
  try {
    record.value = await api.deals.update(record.value.id, { stage: next as Deal['stage'] })
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  }
}

async function toggleActivityDone(act: Activity) {
  if (!canEdit.value) return
  try {
    await api.activities.update(act.id, { done: !act.done })
    await load(true)
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  }
}

async function confirmDelete() {
  if (!record.value) return
  await api.deals.remove(record.value.id)
  location.assign('/deals')
}
</script>

<template>
  <Page :title="record?.title ?? 'Deal'">
    <template #header>
      <Stack :gap="1">
        <Link to="/deals" class="crm-back">‹ Deals</Link>
        <h1 class="weft-page__title">{{ record?.title ?? 'Deal' }}</h1>
      </Stack>
    </template>

    <template v-if="record" #actions>
      <Stack direction="row" :gap="2" wrap>
        <LogActivityDialog :deal="record" :company-name="record.company?.name ?? ''" @saved="load(true)" />
        <Button v-if="canEdit" label="Edit" icon="pencil" variant="ghost" tone="neutral" size="sm" @click="editOpen = true" />
        <Button v-if="canDelete" label="Delete" icon="trash" variant="ghost" tone="danger" size="sm" @click="deleteOpen = true" />
      </Stack>
    </template>

    <Stack :gap="6">
      <Skeleton v-if="loading" height="10rem" />
      <EmptyState v-else-if="missing" icon="handshake" title="No deal has that id." description="It may belong to another workspace or have been removed.">
        <template #actions>
          <Button to="/deals" label="All deals" variant="outline" tone="neutral" />
        </template>
      </EmptyState>
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <template v-else-if="record">
        <div class="crm-facts-grid">
          <div class="crm-fact">
            <div class="crm-fact__label">Deal value</div>
            <div class="crm-fact__value">{{ money(record.amount) }}</div>
            <div v-if="record.close_date" class="dash-meta">Close {{ wireTimeText(record.close_date, 'date') }}</div>
            <div v-if="record.stage === 'won' && record.won_at" class="dash-meta">Won {{ wireTimeText(record.won_at, 'date') }}</div>
          </div>

          <div class="crm-fact">
            <div class="crm-fact__label">Stage</div>
            <div class="crm-fact__value">
              <Select
                v-if="canEdit"
                :model-value="record.stage"
                :items="stageItems"
                aria-label="Deal stage"
                @update:model-value="changeStage"
              />
              <Badge v-else :label="stageLabel(record.stage)" variant="soft" />
            </div>
          </div>

          <div class="crm-fact">
            <div class="crm-fact__label">Company</div>
            <div class="crm-fact__value">
              <Link v-if="record.company" :to="`/companies/${record.company.id}`">{{ record.company.name }}</Link>
              <span v-else>—</span>
            </div>
            <div v-if="record.contact" class="dash-meta">
              Contact: <Link :to="`/contacts/${record.contact.id}`">{{ record.contact.name }}</Link>
            </div>
          </div>
        </div>

        <Card v-if="record.notes">
          <template #header>Notes</template>
          <p>{{ record.notes }}</p>
        </Card>

        <Section title="Activities">
          <Stack v-if="activities.length > 0" :gap="2">
            <div v-for="a in activities" :key="a.id" class="crm-agenda-row">
              <Stack :gap="1">
                <Link :to="`/activities/${a.id}`" class="dash-name">{{ a.subject }}</Link>
                <span class="dash-meta">
                  {{ [a.kind, wireTimeText(a.due_at, 'datetime')].filter(Boolean).join(' · ') }}
                </span>
              </Stack>
              <Stack direction="row" :gap="2" align="center">
                <Badge :label="a.done ? 'Done' : 'Open'" :tone="a.done ? 'success' : 'neutral'" variant="soft" />
                <Button
                  v-if="canEdit"
                  :label="a.done ? 'Reopen' : 'Mark done'"
                  variant="ghost"
                  tone="neutral"
                  size="sm"
                  @click="toggleActivityDone(a)"
                />
              </Stack>
            </div>
          </Stack>
          <EmptyState v-else title="No activities on this deal yet" description="Log a call, note or follow-up date to keep this deal moving." />
        </Section>

        <EntityDialog
          v-if="canEdit"
          v-model:open="editOpen"
          :record="record"
          :schema="schema.DealInput"
          :update="api.deals.update"
          :fields="dealFields"
          name="deal"
          label-key="title"
          @saved="load(true)"
          @error="handleWorkspaceError"
        />

        <ConfirmDialog
          v-if="canDelete"
          v-model:open="deleteOpen"
          :title="`Delete ${record.title}?`"
          description="This permanently removes the deal from this workspace."
          confirm-label="Delete"
          tone="danger"
          :on-confirm="confirmDelete"
          :on-error="(e) => { if (!handleWorkspaceError(e)) problem = entityProblem(e, new Set()).message }"
        />
      </template>
    </Stack>
  </Page>
</template>
