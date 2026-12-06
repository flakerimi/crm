<script setup vapor lang="ts">
// Workspace-scoped contacts table: links each contact and company, gates CRUD
// on the tab's workspace role, and refreshes on workspace live events.
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import type { EntityFieldConfig, TableColumn } from '@weft/ui'
import { api, schema, type Contact } from '../.weft-types/api.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'

const table = useTemplateRef<{ refresh(opts?: { quiet?: boolean }): Promise<void> }>('table')
const companiesOptions = ref<{ label: string; value: number }[]>([])

async function loadChoices() {
  const epoch = workspaceEpoch.value
  const list = await workspaceChoices(() => api.companies.all())
  if (epoch === workspaceEpoch.value) companiesOptions.value = list
}

onMounted(() => {
  void loadChoices()
})

useWorkspaceLive(['contacts', 'companies'], () => {
  void loadChoices()
  void table.value?.refresh({ quiet: true })
})

const resource = computed(() => ({
  list: api.contacts.list,
  create: canInWorkspace('create') ? api.contacts.create : undefined,
  update: canInWorkspace('edit') ? api.contacts.update : undefined,
  remove: canInWorkspace('delete') ? api.contacts.remove : undefined,
}))

const fullName = (c: Contact) => [c.first_name, c.last_name].filter(Boolean).join(' ')

const columns: TableColumn<Contact>[] = [
  { key: 'first_name', label: 'Name', sortable: true, rowHeader: true },
  { key: 'title', label: 'Title', sortable: true },
  { key: 'company_id', label: 'Company', sortable: true, format: (_, row) => row.company?.name ?? '' },
  { key: 'email', label: 'Email', sortable: true },
  { key: 'phone', label: 'Phone', sortable: true },
]
const fields = computed<EntityFieldConfig[]>(() => [
  { name: 'first_name', label: 'First name' },
  { name: 'last_name', label: 'Last name' },
  { name: 'email', label: 'Email' },
  { name: 'phone', label: 'Phone' },
  { name: 'title', label: 'Title' },
  { name: 'company_id', label: 'Company', control: 'select', items: companiesOptions.value },
  { name: 'notes', label: 'Notes', control: 'textarea' },
])
</script>

<template>
  <DataTable
    ref="table"
    :resource="resource"
    :schema="schema.ContactInput"
    :columns="columns"
    :fields="fields"
    name="contact"
    label-key="first_name"
    caption="Contacts"
    empty-title="No contacts"
    empty-description="Add a contact and associate them with a customer company."
    @error="handleWorkspaceError"
  >
    <template #first_name-cell="{ row }">
      <Link :to="`/contacts/${row.id}`" class="dash-name">{{ fullName(row) }}</Link>
    </template>
    <template #company_id-cell="{ row }">
      <Link v-if="row.company" :to="`/companies/${row.company.id}`">{{ row.company.name }}</Link>
    </template>
  </DataTable>
</template>
