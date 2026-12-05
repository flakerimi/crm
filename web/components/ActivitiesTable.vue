<script setup vapor lang="ts">
// An island on /activities: the activities from the server, searched, sorted,
// filtered and paged there, through DataTable, which makes, changes and
// deletes them in its dialog with the rules the server has. weft scaffold
// wrote it; it is yours to change.
import { computed, onMounted, ref } from 'vue'
import { requireSession, sessionEnded, useSession, useDateFields, wireTimeText, type DataTableFilter, type EntityFieldConfig, type TableColumn } from '@weft/ui'
import { api, ApiError, schema, type Activity } from '../.weft-types/api.ts'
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
const contactsOptions = ref<{ label: string; value: number }[]>([])
const dealsOptions = ref<{ label: string; value: number }[]>([])
onMounted(async () => {
  // Asked only once the visitor is known to read the activities.
  if (!(await requireSession({ perm: 'activities:read' }))) return
  contactsOptions.value = await choicesOf(can, 'contacts:read', () => api.contacts.all())
  dealsOptions.value = await choicesOf(can, 'deals:read', () => api.deals.all())
})

// The dialog's date and time controls: a DatePicker, and an InputTime beside it.
useDateFields()

const columns: TableColumn<Activity>[] = [
  { key: 'kind', label: 'Kind', sortable: true },
  { key: 'subject', label: 'Subject', sortable: true, rowHeader: true },
  { key: 'due_at', label: 'Due at', sortable: true, format: (v) => wireTimeText(v, 'datetime') },
  { key: 'done', label: 'Done', sortable: true },
  { key: 'contact_id', label: 'Contact', sortable: true, format: (_, row) => row.contact?.name ?? '' },
  { key: 'deal_id', label: 'Deal', sortable: true, format: (_, row) => row.deal?.name ?? '' },
]
const filterDefs: DataTableFilter[] = [
  { key: 'kind', label: 'Kind', items: [{ label: 'Note', value: 'note' }, { label: 'Call', value: 'call' }, { label: 'Email', value: 'email' }, { label: 'Meeting', value: 'meeting' }] },
  { key: 'done', label: 'Done', items: [{ label: 'Yes', value: 'true' }, { label: 'No', value: 'false' }] },
]
const fields = computed<EntityFieldConfig[]>(() => [
  { name: 'kind', label: 'Kind' },
  { name: 'subject', label: 'Subject' },
  { name: 'body', label: 'Body', control: 'textarea' },
  { name: 'due_at', label: 'Due at' },
  { name: 'done', label: 'Done' },
  { name: 'contact_id', label: 'Contact', control: 'select', items: contactsOptions.value },
  { name: 'deal_id', label: 'Deal', control: 'select', items: dealsOptions.value },
])

// Read the page again, quietly, as the workspace's activities change.
const table = useTemplateRef<{ refresh: (o?: { quiet?: boolean }) => unknown }>('table')
useWorkspaceLive(['activities'], () => void table.value?.refresh({ quiet: true }))
</script>

<template>
  <Guard perm="activities:read">
    <DataTable
      :resource="api.activities"
      :schema="schema.ActivityInput"
      :columns="columns"
      perm="activities"
      ref="table"
      :filter-defs="filterDefs"
      :fields="fields"
      name="activity"
      label-key="subject"
      caption="Activities"
      empty-title="No activities"
      empty-description="Make one with New activity, or change the search."
      @error="listFailed"
    >
      <template #subject-cell="{ row }">
        <Link :to="`/activities/${row.id}`">{{ row.subject }}</Link>
      </template>
      <template #kind-cell="{ row }">
        <Badge v-if="row.kind" :label="row.kind" variant="soft" />
      </template>
      <template #done-cell="{ row }">
        <Badge v-if="row.done != null" :label="row.done ? 'Yes' : 'No'" :tone="row.done ? 'success' : 'neutral'" variant="soft" />
      </template>
    </DataTable>
    <template #loading><Skeleton height="12rem" /></template>
  </Guard>
</template>
