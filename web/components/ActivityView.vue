<script setup vapor lang="ts">
// An island on the run-time page /activities/[id]: reads the id from the
// address, asks api.activities.show, and shows the activity, or that there is
// none with that id. weft scaffold wrote it; it is yours to change.
import { onMounted, ref } from 'vue'
import { entityProblem, requireSession, useParams, wireTimeText } from '@weft/ui'
import { api, ApiError, type Activity } from '../.weft-types/api.ts'

const record = ref<Activity | null>(null)
const missing = ref(false)
const problem = ref('')
const loading = ref(true)

// Only an id as the server writes one: digits with no leading zero, so
// /activities/0x2a is not record 42.
function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

onMounted(async () => {
  try {
    if (!(await requireSession({ perm: 'activities:read' }))) return
    const id = idOf(useParams('/activities/:id').id)
    if (id === null) missing.value = true
    else record.value = await api.activities.show(id)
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
  <Guard perm="activities:read">
    <Stack :gap="4">
      <Skeleton v-if="loading" height="8rem" />
      <EmptyState v-else-if="missing" title="No activity has that id." />
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <Card v-else-if="record">
        <template #header>{{ record.subject }}</template>
        <Stack :gap="2">
          <span>Kind: {{ shown(record.kind) }}</span>
          <span>Subject: {{ shown(record.subject) }}</span>
          <span>Body: {{ shown(record.body) }}</span>
          <span>Due at: {{ wireTimeText(record.due_at, 'datetime') }}</span>
          <span>Done: {{ yesNo(record.done) }}</span>
          <span>Contact: {{ record.contact?.name ?? '' }}</span>
          <span>Deal: {{ record.deal?.name ?? '' }}</span>
          <span>Made {{ moment(record.created_at) }}, changed {{ moment(record.updated_at) }}</span>
        </Stack>
      </Card>
      <Link to="/activities">Back to the activities</Link>
    </Stack>
    <template #loading><Skeleton height="8rem" /></template>
  </Guard>
</template>
