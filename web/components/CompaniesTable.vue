<script setup vapor lang="ts">
// An island on /companies: the companies from the server, searched, sorted,
// filtered and paged there, through DataTable, which makes, changes and
// deletes them in its dialog with the rules the server has. weft scaffold
// wrote it; it is yours to change.
import { sessionEnded, type EntityFieldConfig, type TableColumn } from '@weft/ui'
import { api, ApiError, schema, type Company } from '../.weft-types/api.ts'
import { useTemplateRef } from 'vue'
import { useWorkspaceLive } from '../workspace.ts'

// The session can end while the list is open (signed out in another tab):
// the next page, sort or search is a 401, so the session is asked again
// and the visitor sent to sign in and back.
function listFailed(e: unknown) {
  if (e instanceof ApiError && e.status === 401) void sessionEnded()
}

const columns: TableColumn<Company>[] = [
  { key: 'name', label: 'Name', sortable: true, rowHeader: true },
  { key: 'domain', label: 'Domain', sortable: true },
  { key: 'industry', label: 'Industry', sortable: true },
  { key: 'phone', label: 'Phone', sortable: true },
]
const fields: EntityFieldConfig[] = [
  { name: 'name', label: 'Name' },
  { name: 'domain', label: 'Domain' },
  { name: 'industry', label: 'Industry' },
  { name: 'phone', label: 'Phone' },
  { name: 'address', label: 'Address', control: 'textarea' },
]

// Read the page again, quietly, as the workspace's companies change.
const table = useTemplateRef<{ refresh: (o?: { quiet?: boolean }) => unknown }>('table')
useWorkspaceLive(['companies'], () => void table.value?.refresh({ quiet: true }))
</script>

<template>
  <Guard perm="companies:read">
    <DataTable
      :resource="api.companies"
      :schema="schema.CompanyInput"
      :columns="columns"
      perm="companies"
      ref="table"
      :fields="fields"
      name="company"
      caption="Companies"
      empty-title="No companies"
      empty-description="Make one with New company, or change the search."
      @error="listFailed"
    >
      <template #name-cell="{ row }">
        <Link :to="`/companies/${row.id}`">{{ row.name }}</Link>
      </template>
    </DataTable>
    <template #loading><Skeleton height="12rem" /></template>
  </Guard>
</template>
