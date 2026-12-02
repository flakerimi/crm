<script setup vapor lang="ts">
// An island on the run-time page /deals/[id]: reads the id from the address,
// asks api.deals.show, and shows the deal, or that there is none with that
// id. weft scaffold wrote it; it is yours to change.
import { onMounted, ref } from 'vue'
import { entityProblem, requireSession, useParams, wireTimeText } from '@weft/ui'
import { api, ApiError, type Deal } from '../.weft-types/api.ts'

const record = ref<Deal | null>(null)
const missing = ref(false)
const problem = ref('')
const loading = ref(true)

// Only an id as the server writes one: digits with no leading zero, so
// /deals/0x2a is not record 42.
function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

onMounted(async () => {
  try {
    if (!(await requireSession({ perm: 'deals:read' }))) return
    const id = idOf(useParams('/deals/:id').id)
    if (id === null) missing.value = true
    else record.value = await api.deals.show(id)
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
  <Guard perm="deals:read">
    <Stack :gap="4">
      <Skeleton v-if="loading" height="8rem" />
      <EmptyState v-else-if="missing" title="No deal has that id." />
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <Card v-else-if="record">
        <template #header>{{ record.title }}</template>
        <Stack :gap="2">
          <span>Title: {{ shown(record.title) }}</span>
          <span>Amount: {{ number(record.amount) }}</span>
          <span>Stage: {{ shown(record.stage) }}</span>
          <span>Close date: {{ wireTimeText(record.close_date, 'date') }}</span>
          <span>Company: {{ record.company?.name ?? '' }}</span>
          <span>Contact: {{ record.contact?.name ?? '' }}</span>
          <span>Notes: {{ shown(record.notes) }}</span>
          <span>Made {{ moment(record.created_at) }}, changed {{ moment(record.updated_at) }}</span>
        </Stack>
      </Card>
      <Link to="/deals">Back to the deals</Link>
    </Stack>
    <template #loading><Skeleton height="8rem" /></template>
  </Guard>
</template>
