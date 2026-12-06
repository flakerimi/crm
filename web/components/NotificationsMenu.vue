<script setup vapor lang="ts">
// Header notifications popover (bottom sheet on touch): overdue and due-today
// follow-ups in the active workspace plus live session updates, cleared on
// workspace switch.
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../.weft-types/api.ts'
import { classifyAgendaAndNotifications, type NotificationItem } from '../notifications.ts'
import {
  handleWorkspaceError,
  onWorkspaceClear,
  openWorkspace,
  recentWorkspaceEvents,
  useWorkspaceLive,
  workspace,
  workspaceEpoch,
} from '../workspace.ts'

const open = ref(false)
const items = ref<NotificationItem[]>([])
const dueCount = ref(0)

async function load() {
  const ws = await openWorkspace()
  if (!ws) {
    items.value = []
    dueCount.value = 0
    return
  }
  const epoch = workspaceEpoch.value
  try {
    const list = await api.activities.list({ per_page: 50, sort: 'due_at', filter: { done: 'false' } })
    if (epoch !== workspaceEpoch.value) return
    const classified = classifyAgendaAndNotifications(list.items, ws.id, ws.name)
    dueCount.value = classified.dueCount
    items.value = classified.notifications
  } catch (e) {
    handleWorkspaceError(e)
  }
}

onWorkspaceClear(() => {
  items.value = []
  dueCount.value = 0
})

onMounted(() => {
  void load()
})

watch(() => workspace.value?.id, () => {
  void load()
})

useWorkspaceLive(['activities', 'deals'], () => {
  void load()
})

const liveNotes = computed(() =>
  recentWorkspaceEvents.value.slice(0, 4).map((ev, idx) => ({
    id: `live-${idx}-${ev.resource}-${ev.id}`,
    text: `${ev.resource} #${ev.id} ${ev.action}`,
  })),
)
</script>

<template>
  <Popover v-model:open="open" title="Notifications" placement="bottom-end">
    <Chip :show="dueCount > 0" :text="dueCount" tone="danger" :label="`${dueCount} follow-ups due`">
      <Button variant="ghost" tone="neutral" size="sm" icon="bell" aria-label="Notifications" />
    </Chip>
    <template #content="{ close }">
      <div class="crm-popover-panel">
        <Stack :gap="3">
          <Stack direction="row" justify="between" align="center">
            <strong>Notifications</strong>
            <Link to="/notifications" @click="close()">All →</Link>
          </Stack>
          <Stack v-if="items.length > 0" :gap="2">
            <div v-for="n in items.slice(0, 5)" :key="n.id" class="crm-agenda-row">
              <Stack :gap="1">
                <Link :to="n.href" class="dash-name" @click="close()">{{ n.title }}</Link>
                <span class="dash-meta">{{ n.subtitle }}</span>
              </Stack>
              <Badge v-if="n.overdue" label="Overdue" tone="danger" variant="soft" />
            </div>
          </Stack>
          <p v-else class="crm-eyebrow">No overdue or due-today follow-ups in {{ workspace?.name ?? 'this workspace' }}.</p>
          <Stack v-if="liveNotes.length > 0" :gap="1">
            <Divider />
            <span class="crm-eyebrow">Recent live updates</span>
            <span v-for="ev in liveNotes" :key="ev.id" class="dash-meta">{{ ev.text }}</span>
          </Stack>
        </Stack>
      </div>
    </template>
  </Popover>
</template>
