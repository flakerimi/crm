<script setup vapor lang="ts">
// An island on /deals: the deals from the server, searched, sorted, filtered
// and paged there, through DataTable, which makes, changes and deletes them
// in its dialog with the rules the server has. weft scaffold wrote it; it is
// yours to change.
import { computed, onMounted, ref } from 'vue'
import { requireSession, sessionEnded, useSession, useDateFields, wireTimeText, type DataTableFilter, type EntityFieldConfig, type TableColumn } from '@weft/ui'
import { api, ApiError, schema, type Deal } from '../.weft-types/api.ts'
import { useTemplateRef } from 'vue'
import { useWorkspaceLive } from '../workspace.ts'
import { choicesOf } from '../lookups.ts'

// The session can end while the list is open (signed out in another tab):
// the next page, sort or search is a 401, so the session is asked again
// and the visitor sent to sign in and back.
function listFailed(e: unknown) {
  if (e instanceof ApiError && e.status === 401) void sessionEnded()
}

// The choices of each relation, the records' names from /all.
// Each is asked only with its own permission; see lookups.ts.
const { can } = useSession()
const companiesOptions = ref<{ label: string; value: number }[]>([])
const contactsOptions = ref<{ label: string; value: number }[]>([])
onMounted(async () => {
  // Asked only once the visitor is known to read the deals.
  if (!(await requireSession({ perm: 'deals:read' }))) return
  companiesOptions.value = await choicesOf(can, 'companies:read', () => api.companies.all())
  contactsOptions.value = await choicesOf(can, 'contacts:read', () => api.contacts.all())
})

// The dialog's date and time controls: a DatePicker, and an InputTime beside it.
useDateFields()

const number = (v: unknown) => (v == null ? '' : (v as number).toLocaleString())

const columns: TableColumn<Deal>[] = [
  { key: 'title', label: 'Title', sortable: true, rowHeader: true },
  { key: 'amount', label: 'Amount', sortable: true, align: 'end', format: number },
  { key: 'stage', label: 'Stage', sortable: true },
  { key: 'close_date', label: 'Close date', sortable: true, format: (v) => wireTimeText(v, 'date') },
  { key: 'company_id', label: 'Company', sortable: true, format: (_, row) => row.company?.name ?? '' },
  { key: 'contact_id', label: 'Contact', sortable: true, format: (_, row) => row.contact?.name ?? '' },
]
const filterDefs: DataTableFilter[] = [
  { key: 'stage', label: 'Stage', items: [{ label: 'Lead', value: 'lead' }, { label: 'Qualified', value: 'qualified' }, { label: 'Proposal', value: 'proposal' }, { label: 'Won', value: 'won' }, { label: 'Lost', value: 'lost' }] },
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

// Read the page again, quietly, as the workspace's deals change.
const table = useTemplateRef<{ refresh: (o?: { quiet?: boolean }) => unknown }>('table')
useWorkspaceLive(['deals'], () => void table.value?.refresh({ quiet: true }))
</script>

<template>
  <Guard perm="deals:read">
    <DataTable
      :resource="api.deals"
      :schema="schema.DealInput"
      :columns="columns"
      perm="deals"
      ref="table"
      :filter-defs="filterDefs"
      :fields="fields"
      name="deal"
      label-key="title"
      caption="Deals"
      empty-title="No deals"
      empty-description="Make one with New deal, or change the search."
      @error="listFailed"
    >
      <template #title-cell="{ row }">
        <Link :to="`/deals/${row.id}`">{{ row.title }}</Link>
      </template>
      <template #stage-cell="{ row }">
        <Badge v-if="row.stage" :label="row.stage" variant="soft" />
      </template>
    </DataTable>
    <template #loading><Skeleton height="12rem" /></template>
  </Guard>
</template>
