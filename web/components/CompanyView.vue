<script setup vapor lang="ts">
// Linked company detail view (/companies/[id], crm-ui v13): company facts,
// workspace-role-gated Edit/Delete and quick Add contact / Add deal, plus
// related deals and contacts in the active workspace.
import { computed, onMounted, ref } from 'vue'
import { entityProblem, useDateFields, useParams, type EntityFieldConfig } from '@weft/ui'
import { api, ApiError, schema, type Company, type Contact, type Deal } from '../.weft-types/api.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'

useDateFields()

const record = ref<Company | null>(null)
const deals = ref<Deal[]>([])
const contacts = ref<Contact[]>([])
const contactsOptions = ref<{ label: string; value: number }[]>([])
const missing = ref(false)
const problem = ref('')
const loading = ref(true)

const editOpen = ref(false)
const deleteOpen = ref(false)
const addContactOpen = ref(false)
const addDealOpen = ref(false)

const canCreate = computed(() => canInWorkspace('create'))
const canEdit = computed(() => canInWorkspace('edit'))
const canDelete = computed(() => canInWorkspace('delete'))

function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

const money = (v: number | null | undefined) =>
  v == null ? '' : v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })

const companyFields: EntityFieldConfig[] = [
  { name: 'name', label: 'Name' },
  { name: 'domain', label: 'Domain' },
  { name: 'industry', label: 'Industry' },
  { name: 'phone', label: 'Phone' },
  { name: 'address', label: 'Address', control: 'textarea' },
]

const contactFields: EntityFieldConfig[] = [
  { name: 'first_name', label: 'First name' },
  { name: 'last_name', label: 'Last name' },
  { name: 'email', label: 'Email' },
  { name: 'phone', label: 'Phone' },
  { name: 'title', label: 'Title' },
  { name: 'company_id', hidden: true },
  { name: 'notes', label: 'Notes', control: 'textarea' },
]

const dealFields = computed<EntityFieldConfig[]>(() => [
  { name: 'title', label: 'Title' },
  { name: 'amount', label: 'Amount' },
  { name: 'stage', label: 'Stage' },
  { name: 'close_date', label: 'Close date' },
  { name: 'company_id', hidden: true },
  { name: 'contact_id', label: 'Contact', control: 'select', items: contactsOptions.value },
  { name: 'notes', label: 'Notes', control: 'textarea' },
])

async function load(quiet = false) {
  const id = idOf(useParams('/companies/:id').id)
  if (id === null) {
    missing.value = true
    loading.value = false
    return
  }
  const epoch = workspaceEpoch.value
  if (!quiet) loading.value = true
  problem.value = ''
  try {
    const [co, dls, cts, ctOpts] = await Promise.all([
      api.companies.show(id),
      api.deals.list({ per_page: 50, filter: { company_id: String(id) } }),
      api.contacts.list({ per_page: 50, filter: { company_id: String(id) } }),
      workspaceChoices(() => api.contacts.all()),
    ])
    if (epoch !== workspaceEpoch.value) return
    record.value = co
    deals.value = dls.items
    contacts.value = cts.items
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

useWorkspaceLive(['companies', 'deals', 'contacts'], () => {
  void load(true)
})

async function confirmDelete() {
  if (!record.value) return
  await api.companies.remove(record.value.id)
  location.assign('/companies')
}
</script>

<template>
  <Page :title="record?.name ?? 'Company'">
    <template #header>
      <Stack :gap="1">
        <Link to="/companies" class="crm-back">‹ Companies</Link>
        <h1 class="weft-page__title">{{ record?.name ?? 'Company' }}</h1>
        <p v-if="record && (record.industry || record.domain)" class="crm-eyebrow">
          {{ [record.industry, record.domain].filter(Boolean).join(' · ') }}
        </p>
      </Stack>
    </template>

    <template v-if="record" #actions>
      <Stack direction="row" :gap="2" wrap>
        <Button v-if="canCreate" label="Add deal" icon="plus" size="sm" @click="addDealOpen = true" />
        <Button v-if="canCreate" label="Add contact" icon="user-plus" variant="outline" tone="neutral" size="sm" @click="addContactOpen = true" />
        <Button v-if="canEdit" label="Edit" icon="pencil" variant="ghost" tone="neutral" size="sm" @click="editOpen = true" />
        <Button v-if="canDelete" label="Delete" icon="trash" variant="ghost" tone="danger" size="sm" @click="deleteOpen = true" />
      </Stack>
    </template>

    <Stack :gap="6">
      <Skeleton v-if="loading" height="10rem" />
      <EmptyState v-else-if="missing" icon="building-2" title="No company has that id." description="It may belong to another workspace or have been removed.">
        <template #actions>
          <Button to="/companies" label="All companies" variant="outline" tone="neutral" />
        </template>
      </EmptyState>
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <template v-else-if="record">
        <div class="crm-facts-grid">
          <div class="crm-fact">
            <div class="crm-fact__label">Domain</div>
            <div class="crm-fact__value">{{ record.domain || '—' }}</div>
          </div>
          <div class="crm-fact">
            <div class="crm-fact__label">Industry</div>
            <div class="crm-fact__value">{{ record.industry || '—' }}</div>
          </div>
          <div class="crm-fact">
            <div class="crm-fact__label">Phone &amp; address</div>
            <div class="crm-fact__value">{{ [record.phone, record.address].filter(Boolean).join(' · ') || '—' }}</div>
          </div>
        </div>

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
          <EmptyState v-else title="No deals for this company yet" description="Create a deal to track pipeline value for this account." />
        </Section>

        <Section title="Contacts">
          <div v-if="contacts.length > 0" class="crm-record-grid">
            <div v-for="c in contacts" :key="c.id" class="crm-record-card">
              <Link :to="`/contacts/${c.id}`" class="dash-name">
                {{ [c.first_name, c.last_name].filter(Boolean).join(' ') }}
              </Link>
              <span class="dash-meta">{{ [c.title, c.email].filter(Boolean).join(' · ') || 'Contact' }}</span>
            </div>
          </div>
          <EmptyState v-else title="No contacts yet" description="Add the people you work with at this company." />
        </Section>

        <div>
          <Link to="/companies">All companies</Link>
        </div>

        <EntityDialog
          v-if="canEdit"
          v-model:open="editOpen"
          :record="record"
          :schema="schema.CompanyInput"
          :update="api.companies.update"
          :fields="companyFields"
          name="company"
          label-key="name"
          @saved="load(true)"
          @error="handleWorkspaceError"
        />

        <EntityDialog
          v-if="canCreate"
          v-model:open="addContactOpen"
          :schema="schema.ContactInput"
          :create="api.contacts.create"
          :fields="contactFields"
          :defaults="{ company_id: record.id }"
          name="contact"
          title="Add contact"
          @saved="load(true)"
          @error="handleWorkspaceError"
        />

        <EntityDialog
          v-if="canCreate"
          v-model:open="addDealOpen"
          :schema="schema.DealInput"
          :create="api.deals.create"
          :fields="dealFields"
          :defaults="{ company_id: record.id, stage: 'lead', amount: 0 }"
          name="deal"
          title="Add deal"
          @saved="load(true)"
          @error="handleWorkspaceError"
        />

        <ConfirmDialog
          v-if="canDelete"
          v-model:open="deleteOpen"
          :title="`Delete ${record.name}?`"
          description="This permanently removes the company from this workspace."
          confirm-label="Delete"
          tone="danger"
          :on-confirm="confirmDelete"
          :on-error="(e) => { if (!handleWorkspaceError(e)) problem = entityProblem(e, new Set()).message }"
        />
      </template>
    </Stack>
  </Page>
</template>
