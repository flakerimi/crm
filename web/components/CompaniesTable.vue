<script setup vapor lang="ts">
// Workspace-scoped companies table: gates create, edit and delete on the tab's
// workspace role and refreshes over the workspace live stream.
import { computed, useTemplateRef } from 'vue'
import type { EntityFieldConfig, TableColumn } from '@weft/ui'
import { api, schema, type Company } from '../.weft-types/api.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive } from '../workspace.ts'

const table = useTemplateRef<{ refresh(opts?: { quiet?: boolean }): Promise<void> }>('table')

const resource = computed(() => ({
  list: api.companies.list,
  create: canInWorkspace('create') ? api.companies.create : undefined,
  update: canInWorkspace('edit') ? api.companies.update : undefined,
  remove: canInWorkspace('delete') ? api.companies.remove : undefined,
}))

useWorkspaceLive(['companies'], () => {
  void table.value?.refresh({ quiet: true })
})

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
</script>

<template>
  <DataTable
    ref="table"
    :resource="resource"
    :schema="schema.CompanyInput"
    :columns="columns"
    :fields="fields"
    name="company"
    caption="Companies"
    empty-title="No companies"
    empty-description="Add a customer or prospect company to start tracking contacts and deals."
    @error="handleWorkspaceError"
  >
    <template #name-cell="{ row }">
      <Link :to="`/companies/${row.id}`" class="dash-name">{{ row.name }}</Link>
    </template>
  </DataTable>
</template>
