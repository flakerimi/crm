<script setup vapor lang="ts">
// Agreed crm-ui v13 overview content: three metric StatCards, Recent deals by
// stage with regular-weight heading and 5-stage horizontal board, and the Due
// today follow-up agenda.
import { computed, onMounted, ref, watch } from 'vue'
import { entityProblem } from '@weft/ui'
import { api, type Activity, type Deal, type PipelineStats } from '../.weft-types/api.ts'
import { classifyAgendaAndNotifications } from '../notifications.ts'
import { handleWorkspaceError, useWorkspaceLive, workspace, workspaceEpoch } from '../workspace.ts'

const props = withDefaults(
  defineProps<{
    refreshToken?: number
  }>(),
  { refreshToken: 0 },
)

type Stage = Deal['stage']
const stages: Stage[] = ['lead', 'qualified', 'proposal', 'won', 'lost']
const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const money = (v: number) => v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })

const stats = ref<PipelineStats | null>(null)
const recentDeals = ref<Deal[]>([])
const openActivities = ref<number | undefined>(undefined)
const openActivityItems = ref<Activity[]>([])
const problem = ref('')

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
    const [st, dl, ac] = await Promise.all([
      api.deals.stats(),
      api.deals.list({ per_page: 25, sort: '-updated_at' }),
      api.activities.list({ per_page: 40, sort: 'due_at', filter: { done: 'false' } }),
    ])
    if (startEpoch !== workspaceEpoch.value) return
    stats.value = st
    recentDeals.value = dl.items
    openActivities.value = ac.total
    openActivityItems.value = ac.items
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

onMounted(() => {
  void load()
})

watch(() => props.refreshToken, () => {
  void load()
})

useWorkspaceLive(['deals', 'activities'], () => {
  void load()
})

const stageColumns = computed(() =>
  stages.map((stage) => {
    const items = recentDeals.value.filter((d) => d.stage === stage)
    const count = stats.value?.by_stage.find((s) => s.stage === stage)?.deals ?? items.length
    return { stage, label: title(stage), count, items: items.slice(0, 4) }
  }),
)

const wonMonthLabel = computed(() => {
  if (!stats.value) return undefined
  const n = stats.value.won_this_month
  return `${n} ${n === 1 ? 'deal' : 'deals'}`
})

const agenda = computed(() =>
  classifyAgendaAndNotifications(openActivityItems.value, workspace.value?.id, workspace.value?.name ?? 'Workspace').agenda,
)
</script>

<template>
  <Stack :gap="6">
    <Alert v-if="problem" tone="danger" :title="problem" />

    <Grid class="crm-metrics" :cols="{ narrow: 1, regular: 3 }">
      <StatCard label="Open pipeline" :value="stats ? money(stats.open_value) : undefined" :loading="!stats">
        <template #footer><Link to="/pipeline">Open board →</Link></template>
      </StatCard>
      <StatCard label="Won this month" :value="wonMonthLabel" :loading="!stats">
        <template #footer><Link to="/deals">View deals →</Link></template>
      </StatCard>
      <StatCard label="Open activities" :value="openActivities" :loading="openActivities === undefined && !problem">
        <template #footer><Link to="/activities">View activities →</Link></template>
      </StatCard>
    </Grid>

    <Section class="crm-board-section" title="Recent deals by stage">
      <template #actions>
        <Link to="/deals">List view →</Link>
      </template>
      <div class="crm-kanban" tabindex="0" role="region" aria-label="Recent deals by stage">
        <section v-for="col in stageColumns" :key="col.stage" class="crm-stage-col">
          <div class="crm-stage-col__head">
            <h3 class="crm-stage-col__title">{{ col.label }}</h3>
            <Badge :label="String(col.count)" variant="outline" tone="neutral" />
          </div>
          <Stack v-if="col.items.length > 0" :gap="2">
            <article v-for="deal in col.items" :key="deal.id" class="crm-ticket" :data-stage="col.stage">
              <Link :to="`/deals/${deal.id}`" class="dash-name">{{ deal.title }}</Link>
              <span v-if="deal.company" class="crm-eyebrow">{{ deal.company.name }}</span>
              <span class="crm-ticket__amount">{{ money(deal.amount) }}</span>
            </article>
          </Stack>
          <p v-else class="crm-eyebrow">No recent deals</p>
        </section>
      </div>
    </Section>

    <Section title="Due today">
      <template #actions>
        <Link to="/activities">All activities →</Link>
      </template>
      <Stack v-if="agenda.length > 0" :gap="3">
        <div v-for="item in agenda" :key="item.id" class="crm-agenda-row">
          <Stack :gap="1">
            <Link :to="item.href" class="dash-name">{{ item.subject }}</Link>
            <span class="crm-eyebrow">{{ item.contextLabel }}</span>
          </Stack>
          <Stack direction="row" :gap="2" align="center">
            <Badge v-if="item.overdue" label="Overdue" tone="danger" variant="soft" />
            <time class="crm-agenda-time">{{ item.timeLabel }}</time>
          </Stack>
        </div>
      </Stack>
      <EmptyState
        v-else
        icon="calendar-check"
        title="No open follow-ups"
        description="Log a call, meeting or note and set a follow-up date to keep your next steps here."
      />
    </Section>
  </Stack>
</template>
