<script setup vapor lang="ts">
// An island on /contacts: the contacts from the server, searched, sorted,
// filtered and paged there, through DataTable, which makes, changes and
// deletes them in its dialog with the rules the server has. weft scaffold
// wrote it; it is yours to change.
import { computed, onMounted, ref } from 'vue'
import { requireSession, sessionEnded, useSession, type EntityFieldConfig, type TableColumn } from '@weft/ui'
import { api, ApiError, schema, type Contact } from '../.weft-types/api.ts'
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
onMounted(async () => {
  // Asked only once the visitor is known to read the contacts.
  if (!(await requireSession({ perm: 'contacts:read' }))) return
  companiesOptions.value = await choicesOf(can, 'companies:read', () => api.companies.all())
})

const columns: TableColumn<Contact>[] = [
  { key: 'first_name', label: 'First name', sortable: true, rowHeader: true },
  { key: 'last_name', label: 'Last name', sortable: true },
  { key: 'email', label: 'Email', sortable: true },
  { key: 'phone', label: 'Phone', sortable: true },
  { key: 'title', label: 'Title', sortable: true },
  { key: 'company_id', label: 'Company', sortable: true, format: (_, row) => row.company?.name ?? '' },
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

// Read the page again, quietly, as the workspace's contacts change.
const table = useTemplateRef<{ refresh: (o?: { quiet?: boolean }) => unknown }>('table')
useWorkspaceLive(['contacts'], () => void table.value?.refresh({ quiet: true }))
</script>

<template>
  <Guard perm="contacts:read">
    <DataTable
      :resource="api.contacts"
      :schema="schema.ContactInput"
      :columns="columns"
      perm="contacts"
      ref="table"
      :fields="fields"
      name="contact"
      label-key="first_name"
      caption="Contacts"
      empty-title="No contacts"
      empty-description="Make one with New contact, or change the search."
      @error="listFailed"
    >
      <template #first_name-cell="{ row }">
        <Link :to="`/contacts/${row.id}`">{{ row.first_name }}</Link>
      </template>
    </DataTable>
    <template #loading><Skeleton height="12rem" /></template>
  </Guard>
</template>
