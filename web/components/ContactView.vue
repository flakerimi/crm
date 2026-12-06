<script setup vapor lang="ts">
// Linked contact detail view (/contacts/[id], crm-ui v13): contact details with
// clickable company link, related deals, recent activities, and Log a call.
import { computed, onMounted, ref } from 'vue'
import { entityProblem, useParams, wireTimeText, type EntityFieldConfig } from '@weft/ui'
import { api, ApiError, schema, type Activity, type Contact, type Deal } from '../.weft-types/api.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'
import LogActivityDialog from './LogActivityDialog.vue'

const record = ref<Contact | null>(null)
const deals = ref<Deal[]>([])
const activities = ref<Activity[]>([])
const companiesOptions = ref<{ label: string; value: number }[]>([])
const missing = ref(false)
const problem = ref('')
const loading = ref(true)

const editOpen = ref(false)
const deleteOpen = ref(false)

const canEdit = computed(() => canInWorkspace('edit'))
const canDelete = computed(() => canInWorkspace('delete'))

const fullName = computed(() => {
  if (!record.value) return 'Contact'
  return [record.value.first_name, record.value.last_name].filter(Boolean).join(' ') || record.value.email || 'Contact'
})

function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

const money = (v: number | null | undefined) =>
  v == null ? '' : v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })

const contactFields = computed<EntityFieldConfig[]>(() => [
  { name: 'first_name', label: 'First name' },
  { name: 'last_name', label: 'Last name' },
  { name: 'email', label: 'Email' },
  { name: 'phone', label: 'Phone' },
  { name: 'title', label: 'Title' },
  { name: 'company_id', label: 'Company', control: 'select', items: companiesOptions.value },
  { name: 'notes', label: 'Notes', control: 'textarea' },
])

async function load(quiet = false) {
  const id = idOf(useParams('/contacts/:id').id)
  if (id === null) {
    missing.value = true
    loading.value = false
    return
  }
  const epoch = workspaceEpoch.value
  if (!quiet) loading.value = true
  problem.value = ''
  try {
    const [ct, dls, acts, coOpts] = await Promise.all([
      api.contacts.show(id),
      api.deals.list({ per_page: 50, filter: { contact_id: String(id) } }),
      api.activities.list({ per_page: 50, filter: { contact_id: String(id) } }),
      workspaceChoices(() => api.companies.all()),
    ])
    if (epoch !== workspaceEpoch.value) return
    record.value = ct
    deals.value = dls.items
    activities.value = acts.items
    companiesOptions.value = coOpts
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

useWorkspaceLive(['contacts', 'companies', 'deals', 'activities'], () => {
  void load(true)
})

async function confirmDelete() {
  if (!record.value) return
  await api.contacts.remove(record.value.id)
  location.assign('/contacts')
}
</script>

<template>
  <Page :title="fullName">
    <template #header>
      <Stack :gap="1">
        <Link to="/contacts" class="crm-back">‹ Contacts</Link>
        <h1 class="weft-page__title">{{ fullName }}</h1>
        <p v-if="record" class="crm-eyebrow">
          <template v-if="record.title">{{ record.title }}</template>
          <template v-if="record.title && record.company"> · </template>
          <Link v-if="record.company" :to="`/companies/${record.company.id}`">{{ record.company.name }}</Link>
        </p>
      </Stack>
    </template>

    <template v-if="record" #actions>
      <Stack direction="row" :gap="2" wrap>
        <LogActivityDialog
          :contact="record"
          :company-name="record.company?.name ?? ''"
          trigger-label="Log a call"
          trigger-icon="phone"
          @saved="load(true)"
        />
        <Button v-if="canEdit" label="Edit" icon="pencil" variant="ghost" tone="neutral" size="sm" @click="editOpen = true" />
        <Button v-if="canDelete" label="Delete" icon="trash" variant="ghost" tone="danger" size="sm" @click="deleteOpen = true" />
      </Stack>
    </template>

    <Stack :gap="6">
      <Skeleton v-if="loading" height="10rem" />
      <EmptyState v-else-if="missing" icon="contact" title="No contact has that id." description="It may belong to another workspace or have been removed.">
        <template #actions>
          <Button to="/contacts" label="All contacts" variant="outline" tone="neutral" />
        </template>
      </EmptyState>
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <template v-else-if="record">
        <div class="crm-facts-grid">
          <div class="crm-fact">
            <div class="crm-fact__label">Company</div>
            <div class="crm-fact__value">
              <Link v-if="record.company" :to="`/companies/${record.company.id}`">{{ record.company.name }}</Link>
              <span v-else>—</span>
            </div>
          </div>
          <div class="crm-fact">
            <div class="crm-fact__label">Email</div>
            <div class="crm-fact__value">{{ record.email || '—' }}</div>
          </div>
          <div class="crm-fact">
            <div class="crm-fact__label">Phone</div>
            <div class="crm-fact__value">{{ record.phone || '—' }}</div>
          </div>
        </div>

        <Card v-if="record.notes">
          <template #header>Notes</template>
          <p>{{ record.notes }}</p>
        </Card>

        <Section title="Related deals">
          <div v-if="deals.length > 0" class="crm-record-grid">
            <div v-for="d in deals" :key="d.id" class="crm-record-card">
              <Link :to="`/deals/${d.id}`" class="dash-name">{{ d.title }}</Link>
              <Stack direction="row" :gap="2" align="center" wrap>
                <Badge :label="d.stage" variant="soft" />
                <span class="dash-meta">{{ money(d.amount) }}</span>
              </Stack>
            </div>
          </div>
          <EmptyState v-else title="No linked deals" description="Deals linked to this contact appear here." />
        </Section>

        <Section title="Recent activities">
          <Stack v-if="activities.length > 0" :gap="2">
            <div v-for="a in activities" :key="a.id" class="crm-agenda-row">
              <Stack :gap="1">
                <Link :to="`/activities/${a.id}`" class="dash-name">{{ a.subject }}</Link>
                <span class="dash-meta">
                  {{ [a.kind, wireTimeText(a.due_at, 'datetime')].filter(Boolean).join(' · ') }}
                </span>
              </Stack>
              <Badge :label="a.done ? 'Done' : 'Open'" :tone="a.done ? 'success' : 'neutral'" variant="soft" />
            </div>
          </Stack>
          <EmptyState v-else title="No activities logged yet" description="Use Log a call to record notes and schedule follow-ups." />
        </Section>

        <EntityDialog
          v-if="canEdit"
          v-model:open="editOpen"
          :record="record"
          :schema="schema.ContactInput"
          :update="api.contacts.update"
          :fields="contactFields"
          name="contact"
          label-key="first_name"
          @saved="load(true)"
          @error="handleWorkspaceError"
        />

        <ConfirmDialog
          v-if="canDelete"
          v-model:open="deleteOpen"
          :title="`Delete ${fullName}?`"
          description="This permanently removes the contact from this workspace."
          confirm-label="Delete"
          tone="danger"
          :on-confirm="confirmDelete"
          :on-error="(e) => { if (!handleWorkspaceError(e)) problem = entityProblem(e, new Set()).message }"
        />
      </template>
    </Stack>
  </Page>
</template>
