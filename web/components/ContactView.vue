<script setup vapor lang="ts">
// An island on the run-time page /contacts/[id]: reads the id from the
// address, asks api.contacts.show, and shows the contact, or that there is
// none with that id. weft scaffold wrote it; it is yours to change.
import { onMounted, ref } from 'vue'
import { entityProblem, requireSession, useParams } from '@weft/ui'
import { api, ApiError, type Contact } from '../.weft-types/api.ts'

const record = ref<Contact | null>(null)
const missing = ref(false)
const problem = ref('')
const loading = ref(true)

// Only an id as the server writes one: digits with no leading zero, so
// /contacts/0x2a is not record 42.
function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

onMounted(async () => {
  try {
    if (!(await requireSession({ perm: 'contacts:read' }))) return
    const id = idOf(useParams('/contacts/:id').id)
    if (id === null) missing.value = true
    else record.value = await api.contacts.show(id)
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) missing.value = true
    // Said as the components say it: no answer, a non-Warp answer, or a bug.
    else problem.value = entityProblem(e, new Set()).message
  } finally {
    loading.value = false
  }
})

const shown = (v: unknown) => (v == null ? '' : String(v))
const number = (v: number | null | undefined) => (v == null ? '' : v.toLocaleString())
const moment = (v: string | null | undefined) => (v == null ? '' : new Date(v).toLocaleString())
const yesNo = (v: boolean | null | undefined) => (v == null ? '' : v ? 'Yes' : 'No')
</script>

<template>
  <Guard perm="contacts:read">
    <Stack :gap="4">
      <Skeleton v-if="loading" height="8rem" />
      <EmptyState v-else-if="missing" title="No contact has that id." />
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <Card v-else-if="record">
        <template #header>{{ record.first_name }}</template>
        <Stack :gap="2">
          <span>First name: {{ shown(record.first_name) }}</span>
          <span>Last name: {{ shown(record.last_name) }}</span>
          <span>Email: {{ shown(record.email) }}</span>
          <span>Phone: {{ shown(record.phone) }}</span>
          <span>Title: {{ shown(record.title) }}</span>
          <span>Company: {{ record.company?.name ?? '' }}</span>
          <span>Notes: {{ shown(record.notes) }}</span>
          <span>Made {{ moment(record.created_at) }}, changed {{ moment(record.updated_at) }}</span>
        </Stack>
      </Card>
      <Link to="/contacts">Back to the contacts</Link>
    </Stack>
    <template #loading><Skeleton height="8rem" /></template>
  </Guard>
</template>
