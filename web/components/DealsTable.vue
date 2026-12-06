<script setup vapor lang="ts">
// Workspace-scoped deals table: links deal, company and contact pages, gates
// CRUD on the tab's workspace role, and refreshes on workspace live events.
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useDateFields, wireTimeText, type DataTableFilter, type EntityFieldConfig, type TableColumn } from '@weft/ui'
import { api, schema, type Deal } from '../.weft-types/api.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'

useDateFields()

const table = useTemplateRef<{ refresh(opts?: { quiet?: boolean }): Promise<void> }>('table')
const companiesOptions = ref<{ label: string; value: number }[]>([])
const contactsOptions = ref<{ label: string; value: number }[]>([])

async function loadChoices() {
  const epoch = workspaceEpoch.value
  const [co, ct] = await Promise.all([
    workspaceChoices(() => api.companies.all()),
    workspaceChoices(() => api.contacts.all()),
  ])
  if (epoch !== workspaceEpoch.value) return
  companiesOptions.value = co
  contactsOptions.value = ct
}

onMounted(() => {
  void loadChoices()
})

useWorkspaceLive(['deals', 'companies', 'contacts'], () => {
  void loadChoices()
  void table.value?.refresh({ quiet: true })
})

const resource = computed(() => ({
  list: api.deals.list,
  create: canInWorkspace('create') ? api.deals.create : undefined,
  update: canInWorkspace('edit') ? api.deals.update : undefined,
  remove: canInWorkspace('delete') ? api.deals.remove : undefined,
}))

const money = (v: unknown) => (v == null ? '' : (v as number).toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }))

const columns: TableColumn<Deal>[] = [
  { key: 'title', label: 'Deal', sortable: true, rowHeader: true },
  { key: 'company_id', label: 'Company', sortable: true, format: (_, row) => row.company?.name ?? '' },
  { key: 'stage', label: 'Stage', sortable: true },
  { key: 'amount', label: 'Value', sortable: true, align: 'end', format: money },
  { key: 'close_date', label: 'Close date', sortable: true, format: (v) => wireTimeText(v, 'date') },
  { key: 'contact_id', label: 'Contact', sortable: true, format: (_, row) => row.contact?.name ?? '' },
]
const filterDefs: DataTableFilter[] = [
  {
    key: 'stage',
    label: 'Stage',
    items: [
      { label: 'Lead', value: 'lead' },
      { label: 'Qualified', value: 'qualified' },
      { label: 'Proposal', value: 'proposal' },
      { label: 'Won', value: 'won' },
      { label: 'Lost', value: 'lost' },
    ],
  },
]
const fields = computed<EntityFieldConfig[]>(() => [
  { name: 'title', label: 'Title' },
  { name: 'amount', label: 'Amount' },
  { name: 'stage', label: 'Stage' },
  { name: 'close_date', label: 'Close date' },
  { name: 'company_id', label: 'Company', control: 'select', items: companiesOptions.value },
  { name: 'contact_id', label: 'Contact', control: 'select', items: contactsOptions.value },
  { name: 'notes', label: 'Notes', control: 'textarea' },
])
</script>

<template>
  <DataTable
    ref="table"
    :resource="resource"
    :schema="schema.DealInput"
    :columns="columns"
    :filter-defs="filterDefs"
    :fields="fields"
    name="deal"
    label-key="title"
    caption="Deals"
    empty-title="No deals"
    empty-description="Add a deal and advance it through lead, qualified, proposal, won or lost."
    @error="handleWorkspaceError"
  >
    <template #title-cell="{ row }">
      <Link :to="`/deals/${row.id}`" class="dash-name">{{ row.title }}</Link>
    </template>
    <template #company_id-cell="{ row }">
      <Link v-if="row.company" :to="`/companies/${row.company.id}`">{{ row.company.name }}</Link>
    </template>
    <template #contact_id-cell="{ row }">
      <Link v-if="row.contact" :to="`/contacts/${row.contact.id}`">{{ row.contact.name }}</Link>
    </template>
    <template #stage-cell="{ row }">
      <Badge v-if="row.stage" :label="row.stage" variant="soft" />
    </template>
  </DataTable>
</template>
