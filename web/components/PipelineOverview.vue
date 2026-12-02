<script setup vapor lang="ts">
// An island on the front page: the pipeline, from GET /api/deals/stats, and
// how many activities are still open, read again whenever a deal or an
// activity is made, changed or deleted (the deals and activities topics of
// /api/live). A visitor who is not signed in is sent to sign in and back.
import { computed, onMounted, ref } from 'vue'
import { entityProblem, requireSession, sessionEnded, useLive, useSession, type ChartSeries } from '@weft/ui'
import { api, ApiError, type PipelineStats } from '../.weft-types/api.ts'

const stats = ref<PipelineStats | null>(null)
const openActivities = ref<number | undefined>(undefined)
const problem = ref('')
const allowed = ref(false)
const { can } = useSession()
// Known once the session is: false on the server and in the first render,
// so both draw the same.
const readsActivities = ref(false)

// One read at a time: a change that comes during a read asks for one more.
let reading = false
let again = false
async function load() {
  if (!allowed.value) return
  if (reading) {
    again = true
    return
  }
  reading = true
  try {
    stats.value = await api.deals.stats()
    problem.value = ''
    // The activities are another resource: counted only for a visitor who
    // may read them, and a failure there leaves the pipeline drawn.
    if (readsActivities.value) {
      try {
        openActivities.value = (await api.activities.list({ per_page: 1, filter: { done: 'false' } })).total
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) void sessionEnded()
        openActivities.value = undefined
      }
    }
    problem.value = ''
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) void sessionEnded()
    else problem.value = entityProblem(e, new Set()).message
  } finally {
    reading = false
    if (again) {
      again = false
      void load()
    }
  }
}

onMounted(async () => {
  allowed.value = (await requireSession({ perm: 'deals:read' })) !== null
  readsActivities.value = allowed.value && can('activities:read')
  await load()
})
useLive('deals', () => void load(), { onReset: () => void load() })
useLive('activities', () => void load(), { onReset: () => void load() })

const money = (v: number) => v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })
const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

const valueByStage = computed<ChartSeries[]>(() => [
  { name: 'Value', points: (stats.value?.by_stage ?? []).map((s) => ({ x: title(s.stage), y: s.value })) },
])
const dealsByStage = computed(() => (stats.value?.by_stage ?? []).filter((s) => s.deals > 0).map((s) => ({ label: title(s.stage), value: s.deals })))
</script>

<template>
  <Guard perm="deals:read">
    <Stack :gap="6">
      <Alert v-if="problem" tone="danger" :title="problem" />
      <Grid :cols="{ narrow: 1, regular: 2, wide: 4 }">
        <StatCard label="Open pipeline" icon="trending-up" :value="stats ? money(stats.open_value) : undefined" :loading="!stats" />
        <StatCard label="Won" icon="trophy" :value="stats ? money(stats.won_value) : undefined" :loading="!stats" />
        <StatCard label="Won this month" icon="handshake" :value="stats?.won_this_month" :loading="!stats" />
        <StatCard v-if="readsActivities" label="Open activities" icon="list-checks" :value="openActivities" :loading="openActivities === undefined && !problem" />
      </Grid>
      <EmptyState v-if="stats && stats.deals === 0" title="No deals yet" description="Add a company and a contact, then a deal on the Deals page, and the pipeline fills in here." />
      <Grid v-else-if="stats" :cols="{ narrow: 1, regular: 1, wide: 2 }">
        <Card>
          <template #header>Value by stage</template>
          <BarChart :series="valueByStage" label="Deal value by stage" horizontal :y-format="money" />
        </Card>
        <Card>
          <template #header>Deals by stage</template>
          <DonutChart :items="dealsByStage" label="Deals by stage" :total="`${stats.deals.toLocaleString()} deals`" />
        </Card>
      </Grid>
    </Stack>
    <template #loading><Skeleton height="16rem" /></template>
  </Guard>
</template>
