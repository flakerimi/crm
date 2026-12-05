<script setup vapor lang="ts">
// An island: the open and closed deals as a board, a column per stage in
// pipeline order, each column's count and value at its head. A deal moves to
// another stage by its Select, which saves at once; the board is read again
// whenever a deal is made, changed or deleted (the workspace's live stream).
// The board shows the newest 100 deals; the Deals page lists them all.
import { computed, onMounted, ref } from 'vue'
import { entityProblem, requireSession, sessionEnded, useSession } from '@weft/ui'
import { api, ApiError, type Deal } from '../.weft-types/api.ts'
import { useWorkspaceLive } from '../workspace.ts'

type Stage = Deal['stage']
const stages: Stage[] = ['lead', 'qualified', 'proposal', 'won', 'lost']
const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const stageItems = stages.map((s) => ({ label: title(s), value: s }))
const money = (v: number) => v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })

const deals = ref<Deal[] | null>(null)
const total = ref(0)
const problem = ref('')
const allowed = ref(false)
const moving = ref<number | null>(null)
const { can } = useSession()

const columns = computed(() =>
  stages.map((stage) => {
    const items = (deals.value ?? []).filter((d) => d.stage === stage)
    return { stage, items, value: items.reduce((sum, d) => sum + d.amount, 0) }
  }),
)

function failed(e: unknown) {
  if (e instanceof ApiError && e.status === 401) void sessionEnded()
  else problem.value = entityProblem(e, new Set()).message
}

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
    const l = await api.deals.list({ per_page: 100, sort: '-updated_at' })
    deals.value = l.items
    total.value = l.total
    problem.value = ''
  } catch (e) {
    failed(e)
  } finally {
    reading = false
    if (again) {
      again = false
      void load()
    }
  }
}

async function move(deal: Deal, stage: unknown) {
  if (stage === deal.stage || !stages.includes(stage as Stage)) return
  moving.value = deal.id
  try {
    const saved = await api.deals.update(deal.id, { stage: stage as Stage })
    deals.value = (deals.value ?? []).map((d) => (d.id === saved.id ? saved : d))
    problem.value = ''
  } catch (e) {
    failed(e)
  } finally {
    moving.value = null
  }
}

onMounted(async () => {
  allowed.value = (await requireSession({ perm: 'deals:read' })) !== null
  await load()
})
useWorkspaceLive(['deals'], () => void load())
</script>

<template>
  <Guard perm="deals:read">
    <Stack :gap="4">
      <Alert v-if="problem" tone="danger" :title="problem" />
      <Alert v-if="deals && total > deals.length" tone="neutral" :title="`The board shows the ${deals.length} deals changed last, of ${total}.`" />
      <EmptyState v-if="deals && deals.length === 0" title="No deals yet" description="Add one on the Deals page and it appears here in its stage." />
      <Grid v-else :cols="{ narrow: 1, regular: 3, wide: 5 }">
        <Card v-for="col in columns" :key="col.stage" as="section">
          <template #header>{{ title(col.stage) }}</template>
          <template #actions><Badge :label="`${col.items.length} · ${money(col.value)}`" /></template>
          <Stack :gap="3">
            <Card v-for="deal in col.items" :key="deal.id" as="article" :padding="3">
              <Stack :gap="2">
                <Link :to="`/deals/${deal.id}`" standalone>{{ deal.title }}</Link>
                <Badge :label="money(deal.amount)" />
                <Badge v-if="deal.company" :label="deal.company.name" />
                <Select
                  v-if="can('deals:edit')"
                  :model-value="deal.stage"
                  :items="stageItems"
                  size="sm"
                  :loading="moving === deal.id"
                  :disabled="moving === deal.id"
                  @update:model-value="(v: unknown) => move(deal, v)"
                />
                <Badge v-else :label="title(deal.stage)" />
              </Stack>
            </Card>
          </Stack>
        </Card>
      </Grid>
    </Stack>
    <template #loading><Skeleton height="16rem" /></template>
  </Guard>
</template>
