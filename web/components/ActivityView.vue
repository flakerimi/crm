<script setup vapor lang="ts">
// Linked activity detail view (/activities/[id], crm-ui v13): clickable contact
// and deal links, Mark done / Reopen, Record outcome follow-up logger, and
// workspace-role-gated Edit/Delete.
import { computed, onMounted, ref } from 'vue'
import { entityProblem, useDateFields, useParams, wireTimeText, type EntityFieldConfig } from '@weft/ui'
import { api, ApiError, schema, type Activity } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import { workspaceChoices } from '../lookups.ts'
import { canInWorkspace, handleWorkspaceError, useWorkspaceLive, workspaceEpoch } from '../workspace.ts'
import LogActivityDialog from './LogActivityDialog.vue'

useDateFields()

const record = ref<Activity | null>(null)
const contactsOptions = ref<{ label: string; value: number }[]>([])
const dealsOptions = ref<{ label: string; value: number }[]>([])
const missing = ref(false)
const problem = ref('')
const loading = ref(true)
const toggling = ref(false)

const editOpen = ref(false)
const deleteOpen = ref(false)

const canEdit = computed(() => canInWorkspace('edit'))
const canDelete = computed(() => canInWorkspace('delete'))

function idOf(raw: string | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : null
}

const activityFields = computed<EntityFieldConfig[]>(() => [
  { name: 'kind', label: 'Type' },
  { name: 'subject', label: 'Subject' },
  { name: 'body', label: 'Notes', control: 'textarea' },
  { name: 'due_at', label: 'Due at' },
  { name: 'done', label: 'Done' },
  { name: 'contact_id', label: 'Contact', control: 'select', items: contactsOptions.value },
  { name: 'deal_id', label: 'Deal', control: 'select', items: dealsOptions.value },
])

async function load(quiet = false) {
  const id = idOf(useParams('/activities/:id').id)
  if (id === null) {
    missing.value = true
    loading.value = false
    return
  }
  const epoch = workspaceEpoch.value
  if (!quiet) loading.value = true
  problem.value = ''
  try {
    const [act, ctOpts, dlOpts] = await Promise.all([
      api.activities.show(id),
      workspaceChoices(() => api.contacts.all()),
      workspaceChoices(() => api.deals.all()),
    ])
    if (epoch !== workspaceEpoch.value) return
    record.value = act
    contactsOptions.value = ctOpts
    dealsOptions.value = dlOpts
    missing.value = false
  } catch (e) {
    if (epoch !== workspaceEpoch.value) return
    if (handleWorkspaceError(e)) return
    if (e instanceof ApiError && e.status === 404) missing.value = true
    else problem.value = entityProblem(e, new Set()).message
  } finally {
    if (epoch === workspaceEpoch.value) loading.value = false
  }
}

onMounted(() => {
  void load()
})

useWorkspaceLive(['activities', 'contacts', 'deals'], () => {
  void load(true)
})

async function toggleDone() {
  if (!record.value || !canEdit.value) return
  toggling.value = true
  problem.value = ''
  try {
    record.value = await api.activities.update(record.value.id, { done: !record.value.done })
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  } finally {
    toggling.value = false
  }
}

async function confirmDelete() {
  if (!record.value) return
  await api.activities.remove(record.value.id)
  location.assign('/activities')
}
</script>

<template>
  <Page :title="record?.subject ?? 'Activity'">
    <template #header>
      <Stack :gap="1">
        <Link to="/activities" class="crm-back">‹ Activities</Link>
        <h1 class="weft-page__title">{{ record?.subject ?? 'Activity' }}</h1>
        <p v-if="record" class="crm-eyebrow">
          {{ [record.kind, record.due_at ? wireTimeText(record.due_at, 'datetime') : 'No due date'].join(' · ') }}
        </p>
      </Stack>
    </template>

    <template v-if="record" #actions>
      <Stack direction="row" :gap="2" wrap>
        <Button
          v-if="canEdit"
          :label="record.done ? 'Reopen' : 'Mark done'"
          :icon="record.done ? 'rotate-ccw' : 'check'"
          :loading="toggling"
          size="sm"
          @click="toggleDone"
        />
        <LogActivityDialog
          :default-contact-id="record.contact_id ?? null"
          :default-deal-id="record.deal_id ?? null"
          trigger-label="Record outcome"
          trigger-variant="outline"
          @saved="load(true)"
        />
        <Button v-if="canEdit" label="Edit" icon="pencil" variant="ghost" tone="neutral" size="sm" @click="editOpen = true" />
        <Button v-if="canDelete" label="Delete" icon="trash" variant="ghost" tone="danger" size="sm" @click="deleteOpen = true" />
      </Stack>
    </template>

    <Stack :gap="6">
      <Skeleton v-if="loading" height="10rem" />
      <EmptyState v-else-if="missing" icon="list-checks" title="No activity has that id." description="It may belong to another workspace or have been removed.">
        <template #actions>
          <Button to="/activities" label="All activities" variant="outline" tone="neutral" />
        </template>
      </EmptyState>
      <Alert v-else-if="problem" tone="danger" :title="problem" />
      <template v-else-if="record">
        <div class="crm-facts-grid">
          <div class="crm-fact">
            <div class="crm-fact__label">Status</div>
            <div class="crm-fact__value">
              <Badge :label="record.done ? 'Done' : 'Open'" :tone="record.done ? 'success' : 'warning'" variant="soft" />
            </div>
            <div class="dash-meta">Type: {{ record.kind }}</div>
          </div>

          <div class="crm-fact">
            <div class="crm-fact__label">Due</div>
            <div class="crm-fact__value">{{ wireTimeText(record.due_at, 'datetime') || 'No due date' }}</div>
          </div>

          <div class="crm-fact">
            <div class="crm-fact__label">Linked records</div>
            <div class="crm-fact__value">
              <template v-if="record.contact || record.deal">
                <Link v-if="record.contact" :to="`/contacts/${record.contact.id}`">{{ record.contact.name }}</Link>
                <span v-if="record.contact && record.deal"> · </span>
                <Link v-if="record.deal" :to="`/deals/${record.deal.id}`">{{ record.deal.name }}</Link>
              </template>
              <span v-else>—</span>
            </div>
          </div>
        </div>

        <Card v-if="record.body">
          <template #header>Notes</template>
          <p>{{ record.body }}</p>
        </Card>

        <EntityDialog
          v-if="canEdit"
          v-model:open="editOpen"
          :record="record"
          :schema="schema.ActivityInput"
          :update="api.activities.update"
          :fields="activityFields"
          name="activity"
          label-key="subject"
          @saved="load(true)"
          @error="handleWorkspaceError"
        />

        <ConfirmDialog
          v-if="canDelete"
          v-model:open="deleteOpen"
          :title="`Delete ${record.subject}?`"
          description="This permanently removes the activity from this workspace."
          confirm-label="Delete"
          tone="danger"
          :on-confirm="confirmDelete"
          :on-error="(e) => { if (!handleWorkspaceError(e)) problem = entityProblem(e, new Set()).message }"
        />
      </template>
    </Stack>
  </Page>
</template>
