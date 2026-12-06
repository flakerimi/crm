<script setup vapor lang="ts">
// NotificationsPanel: the /notifications screen's content and all its workspace state, drawn
// in AppFrame's slot keyed on the workspace (docs/ui.md, Frame), so it mounts
// with a known workspace and a switch drops it whole.
// Notifications screen (/notifications, crm-ui v13): lists overdue and due-today
// open follow-up activities in the active workspace (linking each to
// /activities/<id>?workspace=<wid>) plus live workspace events in this session.
import { computed, onMounted, ref } from 'vue'
import { api } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import { classifyAgendaAndNotifications, type NotificationItem } from '../notifications.ts'
import {
  handleWorkspaceError,
  recentWorkspaceEvents,
  useWorkspace,
  useWorkspaceLive,
  workspaceEpoch,
} from '../workspace.ts'

const { workspace } = useWorkspace()

const items = ref<NotificationItem[]>([])
const loading = ref(true)
const problem = ref('')

async function load(quiet = false) {
  const ws = workspace.value
  if (!ws) {
    loading.value = false
    return
  }
  const epoch = workspaceEpoch.value
  if (!quiet) loading.value = true
  problem.value = ''
  try {
    const list = await api.activities.list({ per_page: 100, sort: 'due_at', filter: { done: 'false' } })
    if (epoch !== workspaceEpoch.value) return
    items.value = classifyAgendaAndNotifications(list.items, ws.id, ws.name).notifications
  } catch (e) {
    if (epoch !== workspaceEpoch.value) return
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  } finally {
    if (epoch === workspaceEpoch.value) loading.value = false
  }
}

onMounted(() => {
  void load()
})

useWorkspaceLive(['activities', 'deals'], () => {
  void load(true)
})

const liveEvents = computed(() =>
  recentWorkspaceEvents.value.map((ev, idx) => ({
    id: `${idx}-${ev.resource}-${ev.id}-${ev.action}`,
    title: `${ev.resource} #${ev.id} ${ev.action}`,
    href: ['companies', 'contacts', 'deals', 'activities'].includes(ev.resource) && ev.action !== 'deleted'
      ? `/${ev.resource}/${ev.id}`
      : `/${ev.resource}`,
  })),
)
</script>

<template>
  <Page title="Notifications">
    <template #header>
      <Stack :gap="1">
        <Link to="/" class="crm-back">‹ Overview</Link>
        <h1 class="weft-page__title">Notifications</h1>
        <p v-if="workspace" class="crm-eyebrow">{{ workspace.name }} · Overdue and due-today follow-ups</p>
      </Stack>
    </template>

    <Stack :gap="6">
      <Alert v-if="problem" tone="danger" :title="problem" />
      <Skeleton v-if="loading" height="8rem" />

      <template v-else>
        <Section title="Follow-ups due">
          <Stack v-if="items.length > 0" :gap="2">
            <div v-for="n in items" :key="n.id" class="crm-agenda-row">
              <Stack :gap="1">
                <Link :to="n.href" class="dash-name">{{ n.title }}</Link>
                <span class="dash-meta">{{ n.subtitle }}</span>
              </Stack>
              <Badge :label="n.overdue ? 'Overdue' : 'Due today'" :tone="n.overdue ? 'danger' : 'warning'" variant="soft" />
            </div>
          </Stack>
          <EmptyState
            v-else
            icon="bell"
            title="All caught up"
            :description="`No overdue or due-today open follow-ups in ${workspace?.name ?? 'this workspace'}.`"
          >
            <template #actions>
              <Button to="/activities" label="View all activities" variant="outline" tone="neutral" />
            </template>
          </EmptyState>
        </Section>

        <Section v-if="liveEvents.length > 0" title="Recent live changes" description="Updates received in this tab during the current session.">
          <Stack :gap="2">
            <div v-for="ev in liveEvents" :key="ev.id" class="crm-agenda-row">
              <Link :to="ev.href" class="dash-name">{{ ev.title }}</Link>
            </div>
          </Stack>
        </Section>
      </template>
    </Stack>
  </Page>
</template>
