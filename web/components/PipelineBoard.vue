<script setup vapor lang="ts">
// Interactive 5-stage kanban board (/pipeline): scrolls horizontally inside its
// own region so narrow viewports never scroll horizontally, gates stage edits
// on the tab's workspace role, and refreshes on workspace live events.
import { computed, onMounted, ref, watch } from 'vue'
import { entityProblem } from '@weft/ui'
import { api, type Deal } from '../.weft-types/api.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'

const props = withDefaults(
  defineProps<{
    refreshToken?: number
  }>(),
  { refreshToken: 0 },
)

type Stage = Deal['stage']
const stages: Stage[] = ['lead', 'qualified', 'proposal', 'won', 'lost']
const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const stageItems = stages.map((s) => ({ label: title(s), value: s }))
const money = (v: number) => v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })

const deals = ref<Deal[] | null>(null)
const total = ref(0)
const problem = ref('')
const moving = ref<number | null>(null)

const canEdit = computed(() => canInWorkspace('edit'))

const columns = computed(() =>
  stages.map((stage) => {
    const items = (deals.value ?? []).filter((d) => d.stage === stage)
    return { stage, items, value: items.reduce((sum, d) => sum + d.amount, 0) }
  }),
)

let reading = false
let again = false

async function load() {
  if (reading) {
    again = true
    return
  }
  reading = true
  const startEpoch = workspaceEpoch.value
  try {
    const l = await api.deals.list({ per_page: 100, sort: '-updated_at' })
    if (startEpoch !== workspaceEpoch.value) return
    deals.value = l.items
    total.value = l.total
    problem.value = ''
  } catch (e) {
    if (startEpoch !== workspaceEpoch.value) return
    if (!handleWorkspaceError(e)) problem.value = entityProblem(e, new Set()).message
  } finally {
    reading = false
    if (again) {
      again = false
      void load()
    }
  }
}

async function move(deal: Deal, stage: unknown) {
  if (!canEdit.value || stage === deal.stage || !stages.includes(stage as Stage)) return
  moving.value = deal.id
  const startEpoch = workspaceEpoch.value
  try {
    const saved = await api.deals.update(deal.id, { stage: stage as Stage })
    if (startEpoch !== workspaceEpoch.value) return
    deals.value = (deals.value ?? []).map((d) => (d.id === saved.id ? saved : d))
    problem.value = ''
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = entityProblem(e, new Set()).message
  } finally {
    moving.value = null
  }
}

onMounted(() => {
  void load()
})

watch(() => props.refreshToken, () => {
  void load()
})

useWorkspaceLive(['deals'], () => {
  void load()
})
</script>

<template>
  <Stack :gap="4">
    <Alert v-if="problem" tone="danger" :title="problem" />
    <Alert v-if="deals && total > deals.length" tone="neutral" :title="`Showing the ${deals.length} most recently updated deals of ${total}.`" />
    <Skeleton v-if="!deals && !problem" height="14rem" />
    <EmptyState v-else-if="deals && deals.length === 0" icon="kanban" title="No deals yet" description="Add a deal on the Deals page and move it across stages here." />
    <div v-else class="crm-kanban" tabindex="0" role="region" aria-label="Recent deals by stage">
      <section v-for="col in columns" :key="col.stage" class="crm-stage-col">
        <div class="crm-stage-col__head">
          <h3 class="crm-stage-col__title">{{ title(col.stage) }}</h3>
          <Badge :label="`${col.items.length} · ${money(col.value)}`" variant="soft" />
        </div>
        <Stack v-if="col.items.length > 0" :gap="3">
          <article v-for="deal in col.items" :key="deal.id" class="crm-ticket" :data-stage="col.stage">
            <Link :to="`/deals/${deal.id}`" class="dash-name">{{ deal.title }}</Link>
            <Link v-if="deal.company" :to="`/companies/${deal.company.id}`" class="crm-eyebrow">{{ deal.company.name }}</Link>
            <span class="crm-ticket__amount">{{ money(deal.amount) }}</span>
            <Select
              v-if="canEdit"
              :model-value="deal.stage"
              :items="stageItems"
              size="sm"
              :loading="moving === deal.id"
              :disabled="moving === deal.id"
              @update:model-value="(v: unknown) => move(deal, v)"
            />
            <Badge v-else :label="title(deal.stage)" variant="outline" tone="neutral" />
          </article>
        </Stack>
        <p v-else class="crm-eyebrow">No recent deals</p>
      </section>
    </div>
  </Stack>
</template>
