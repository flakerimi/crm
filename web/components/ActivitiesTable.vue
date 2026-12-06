<script setup vapor lang="ts">
// Workspace-scoped activities table: links subject, contact and deal pages,
// gates CRUD on the tab's workspace role, and refreshes on workspace live events.
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useDateFields, wireTimeText, type DataTableFilter, type EntityFieldConfig, type TableColumn } from '@weft/ui'
import { api, schema, type Activity } from '../.weft-types/api.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'

useDateFields()

const table = useTemplateRef<{ refresh(opts?: { quiet?: boolean }): Promise<void> }>('table')
const contactsOptions = ref<{ label: string; value: number }[]>([])
const dealsOptions = ref<{ label: string; value: number }[]>([])

async function loadChoices() {
  const epoch = workspaceEpoch.value
  const [ct, dl] = await Promise.all([
    workspaceChoices(() => api.contacts.all()),
    workspaceChoices(() => api.deals.all()),
  ])
  if (epoch !== workspaceEpoch.value) return
  contactsOptions.value = ct
  dealsOptions.value = dl
}

onMounted(() => {
  void loadChoices()
})

useWorkspaceLive(['activities', 'contacts', 'deals'], () => {
  void loadChoices()
  void table.value?.refresh({ quiet: true })
})

const resource = computed(() => ({
  list: api.activities.list,
  create: canInWorkspace('create') ? api.activities.create : undefined,
  update: canInWorkspace('edit') ? api.activities.update : undefined,
  remove: canInWorkspace('delete') ? api.activities.remove : undefined,
}))

const columns: TableColumn<Activity>[] = [
  { key: 'subject', label: 'Subject', sortable: true, rowHeader: true },
  { key: 'kind', label: 'Type', sortable: true },
  { key: 'due_at', label: 'Follow-up', sortable: true, format: (v) => wireTimeText(v, 'datetime') },
  { key: 'done', label: 'Status', sortable: true },
  { key: 'contact_id', label: 'Contact', sortable: true, format: (_, row) => row.contact?.name ?? '' },
  { key: 'deal_id', label: 'Deal', sortable: true, format: (_, row) => row.deal?.name ?? '' },
]
const filterDefs: DataTableFilter[] = [
  {
    key: 'kind',
    label: 'Type',
    items: [
      { label: 'Call', value: 'call' },
      { label: 'Note', value: 'note' },
      { label: 'Meeting', value: 'meeting' },
      { label: 'Email', value: 'email' },
    ],
  },
  {
    key: 'done',
    label: 'Status',
    items: [
      { label: 'Open', value: 'false' },
      { label: 'Done', value: 'true' },
    ],
  },
]
const fields = computed<EntityFieldConfig[]>(() => [
  { name: 'kind', label: 'Type' },
  { name: 'subject', label: 'Subject' },
  { name: 'body', label: 'Notes', control: 'textarea' },
  { name: 'due_at', label: 'Follow-up' },
  { name: 'done', label: 'Done' },
  { name: 'contact_id', label: 'Contact', control: 'select', items: contactsOptions.value },
  { name: 'deal_id', label: 'Deal', control: 'select', items: dealsOptions.value },
])
</script>

<template>
  <DataTable
    ref="table"
    :resource="resource"
    :schema="schema.ActivityInput"
    :columns="columns"
    :filter-defs="filterDefs"
    :fields="fields"
    name="activity"
    label-key="subject"
    caption="Activities"
    empty-title="No activities"
    empty-description="Log a call, note, email or meeting to track follow-ups."
    @error="handleWorkspaceError"
  >
    <template #subject-cell="{ row }">
      <Link :to="`/activities/${row.id}`" class="dash-name">{{ row.subject }}</Link>
    </template>
    <template #kind-cell="{ row }">
      <Badge v-if="row.kind" :label="row.kind" variant="soft" />
    </template>
    <template #done-cell="{ row }">
      <Badge v-if="row.done != null" :label="row.done ? 'Done' : 'Open'" :tone="row.done ? 'success' : 'neutral'" variant="soft" />
    </template>
    <template #contact_id-cell="{ row }">
      <Link v-if="row.contact" :to="`/contacts/${row.contact.id}`">{{ row.contact.name }}</Link>
    </template>
    <template #deal_id-cell="{ row }">
      <Link v-if="row.deal" :to="`/deals/${row.deal.id}`">{{ row.deal.name }}</Link>
    </template>
  </DataTable>
</template>
