<script setup vapor lang="ts">
// Workspace members screen (/members, crm-ui v13): lists members and pending/past
// workspace invitations, adds existing accounts or sends 7-day email invitations
// within the caller's role ceiling, revokes pending invitations, removes members,
// and lets owners transfer workspace ownership atomically.
import { computed, onMounted, reactive, ref } from 'vue'
import { useSession, wireTimeText } from '@weft/ui'
import { formProblem } from '../answers.ts'
import {
  addWorkspaceMember,
  assignableRoles,
  canManageMember,
  canRevokeInvitation,
  canTransferOwnership,
  handleWorkspaceError,
  hasWorkspaceInvitations,
  hasWorkspaceTransfer,
  inviteWorkspaceMember,
  listWorkspaceInvitations,
  listWorkspaceMembers,
  removeWorkspaceMember,
  revokeWorkspaceInvitation,
  transferWorkspaceOwnership,
  updateWorkspaceMember,
  useWorkspace,
  workspaceEpoch,
  type WorkspaceInvitation,
  type WorkspaceMember,
  type WorkspaceRole,
} from '../workspace.ts'
import AppFrame from './AppFrame.vue'

const { session } = useSession()
const { workspace, role, can } = useWorkspace()

const members = ref<WorkspaceMember[]>([])
const invitations = ref<WorkspaceInvitation[]>([])
const loading = ref(true)
const problem = ref('')
const feedback = ref('')

const inviteOpen = ref(false)
const inviteBusy = ref(false)
const inviteProblem = ref('')
const inviteFields = ref<Record<string, string>>({})
const inviteDraft = reactive<{ email: string; role: WorkspaceRole; mode: 'invite' | 'add' }>({
  email: '',
  role: 'member',
  mode: 'invite',
})

const removeTarget = ref<WorkspaceMember | null>(null)
const transferTarget = ref<WorkspaceMember | null>(null)

const canManage = computed(() => can('manageMembers'))
const invitationsSupported = computed(() => hasWorkspaceInvitations())
const transferSupported = computed(() => hasWorkspaceTransfer())

const allowedRoles = computed(() =>
  assignableRoles(role.value).map((r) => ({
    label: r.charAt(0).toUpperCase() + r.slice(1),
    value: r,
  })),
)

const ownerCount = computed(() => members.value.filter((m) => m.role === 'owner').length)

function roleLabel(r: string): string {
  return r ? r.charAt(0).toUpperCase() + r.slice(1) : ''
}

function canEditTarget(m: WorkspaceMember): boolean {
  return canManageMember(role.value, session.user?.id, m, ownerCount.value)
}

function canTransferTo(m: WorkspaceMember): boolean {
  return transferSupported.value && canTransferOwnership(role.value, session.user?.id, m) && m.role !== 'owner'
}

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
    const [mList, iList] = await Promise.all([
      listWorkspaceMembers(ws.id),
      canManage.value && hasWorkspaceInvitations() ? listWorkspaceInvitations(ws.id) : Promise.resolve([]),
    ])
    if (epoch !== workspaceEpoch.value) return
    members.value = mList
    invitations.value = iList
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

function openAddDialog(mode: 'invite' | 'add') {
  inviteDraft.email = ''
  inviteDraft.role = allowedRoles.value.some((r) => r.value === 'member') ? 'member' : (allowedRoles.value[0]?.value ?? 'viewer')
  inviteDraft.mode = mode
  inviteProblem.value = ''
  inviteFields.value = {}
  inviteOpen.value = true
}

async function submitInviteOrAdd() {
  const ws = workspace.value
  if (!ws) return
  const email = inviteDraft.email.trim()
  if (!email) {
    inviteFields.value = { email: 'Enter an email address.' }
    return
  }
  inviteBusy.value = true
  inviteProblem.value = ''
  inviteFields.value = {}
  feedback.value = ''
  try {
    if (inviteDraft.mode === 'invite' && invitationsSupported.value) {
      await inviteWorkspaceMember(ws.id, email, inviteDraft.role)
      feedback.value = `Sent a 7-day workspace invitation to ${email}.`
    } else {
      await addWorkspaceMember(ws.id, email, inviteDraft.role)
      feedback.value = `Added ${email} to ${ws.name}.`
    }
    inviteOpen.value = false
    await load(true)
  } catch (e) {
    if (!handleWorkspaceError(e)) {
      const parsed = formProblem(e)
      inviteFields.value = parsed.fields
      inviteProblem.value = parsed.message
    }
  } finally {
    inviteBusy.value = false
  }
}

async function changeMemberRole(m: WorkspaceMember, next: unknown) {
  const ws = workspace.value
  if (!ws || typeof next !== 'string' || next === m.role) return
  problem.value = ''
  feedback.value = ''
  try {
    await updateWorkspaceMember(ws.id, m.user_id, next as WorkspaceRole)
    await load(true)
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  }
}

async function confirmRemoveMember() {
  const ws = workspace.value
  const target = removeTarget.value
  if (!ws || !target) return
  await removeWorkspaceMember(ws.id, target.user_id)
  feedback.value = `Removed ${target.email} from ${ws.name}.`
  removeTarget.value = null
  await load(true)
}

async function confirmTransfer() {
  const ws = workspace.value
  const target = transferTarget.value
  if (!ws || !target) return
  await transferWorkspaceOwnership(ws.id, target.user_id)
  feedback.value = `Transferred ownership to ${target.name || target.email}; your role in ${ws.name} is now Administrator.`
  transferTarget.value = null
  await load(true)
}

async function revoke(inv: WorkspaceInvitation) {
  const ws = workspace.value
  if (!ws) return
  problem.value = ''
  feedback.value = ''
  try {
    await revokeWorkspaceInvitation(ws.id, inv.id)
    feedback.value = `Revoked invitation for ${inv.email}.`
    await load(true)
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  }
}
</script>

<template>
  <AppFrame current="/members">
    <Page title="Workspace members">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1 class="weft-page__title">Workspace members</h1>
          <p v-if="workspace" class="crm-eyebrow">{{ workspace.name }} · Your role: {{ roleLabel(workspace.role) }}</p>
        </Stack>
      </template>

      <template v-if="canManage" #actions>
        <Stack direction="row" :gap="2" wrap>
          <Button
            v-if="invitationsSupported"
            label="Invite member"
            icon="mail"
            size="sm"
            @click="openAddDialog('invite')"
          />
          <Button
            label="Add existing account"
            icon="user-plus"
            :variant="invitationsSupported ? 'outline' : 'solid'"
            tone="neutral"
            size="sm"
            @click="openAddDialog('add')"
          />
        </Stack>
      </template>

      <Stack :gap="6">
        <Alert v-if="feedback" tone="success" :title="feedback" />
        <Alert v-if="problem" tone="danger" :title="problem" />
        <Skeleton v-if="loading" height="10rem" />

        <template v-else>
          <Section title="Members" :description="`${members.length} ${members.length === 1 ? 'person' : 'people'} in ${workspace?.name ?? 'this workspace'}.`">
            <Stack v-if="members.length > 0" :gap="3">
              <div v-for="m in members" :key="m.user_id" class="crm-member-row">
                <Stack :gap="1">
                  <strong>{{ m.name || m.email }}</strong>
                  <span class="dash-meta">{{ m.email }}</span>
                </Stack>

                <Stack direction="row" :gap="2" align="center" wrap>
                  <Select
                    v-if="canEditTarget(m)"
                    :model-value="m.role"
                    :items="allowedRoles"
                    :aria-label="`Role for ${m.email}`"
                    @update:model-value="(v) => changeMemberRole(m, v)"
                  />
                  <Badge v-else :label="roleLabel(m.role)" variant="soft" />

                  <Button
                    v-if="canTransferTo(m)"
                    label="Make owner"
                    variant="outline"
                    tone="neutral"
                    size="sm"
                    @click="transferTarget = m"
                  />

                  <Button
                    v-if="canEditTarget(m)"
                    label="Remove"
                    icon="trash"
                    variant="ghost"
                    tone="danger"
                    size="sm"
                    :aria-label="`Remove ${m.email}`"
                    @click="removeTarget = m"
                  />
                </Stack>
              </div>
            </Stack>
            <EmptyState v-else icon="users" title="No members found" />
          </Section>

          <Section
            v-if="canManage && invitationsSupported"
            title="Workspace invitations"
            description="Invitation links are sent by email, work once for 7 days, and can be revoked before they are used."
          >
            <Stack v-if="invitations.length > 0" :gap="2">
              <div v-for="inv in invitations" :key="inv.id" class="crm-member-row">
                <Stack :gap="1">
                  <strong>{{ inv.email }}</strong>
                  <span class="dash-meta">
                    {{ roleLabel(inv.role) }} · {{ inv.state }} · expires {{ wireTimeText(inv.expires_at, 'date') }}
                  </span>
                </Stack>
                <Stack direction="row" :gap="2" align="center">
                  <Badge
                    :label="inv.state"
                    :tone="inv.state === 'pending' ? 'warning' : inv.state === 'accepted' ? 'success' : 'neutral'"
                    variant="soft"
                  />
                  <Button
                    v-if="canRevokeInvitation(role, inv)"
                    label="Revoke"
                    variant="ghost"
                    tone="danger"
                    size="sm"
                    @click="revoke(inv)"
                  />
                </Stack>
              </div>
            </Stack>
            <EmptyState
              v-else
              icon="mail"
              title="No workspace invitations"
              description="Invite a colleague by email to send them a 7-day join link."
            />
          </Section>
        </template>

        <Dialog
          v-model:open="inviteOpen"
          :title="inviteDraft.mode === 'invite' && invitationsSupported ? 'Invite member' : 'Add existing account'"
          :description="
            inviteDraft.mode === 'invite' && invitationsSupported
              ? `Mail a 7-day invitation link to join ${workspace?.name ?? 'this workspace'}.`
              : `Add an email address that already has an account on this CRM to ${workspace?.name ?? 'this workspace'}.`
          "
        >
          <template #body>
            <Stack :gap="4">
              <Alert v-if="inviteProblem" tone="danger" :title="inviteProblem" />
              <FormField label="Email address" required :error="inviteFields.email">
                <Input v-model="inviteDraft.email" type="email" placeholder="elena@example.com" />
              </FormField>
              <FormField label="Workspace role" :error="inviteFields.role">
                <Select v-model="inviteDraft.role" :items="allowedRoles" />
              </FormField>
            </Stack>
          </template>
          <template #footer="{ close }">
            <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
            <Button
              :label="inviteDraft.mode === 'invite' && invitationsSupported ? 'Send invitation' : 'Add member'"
              :loading="inviteBusy"
              @click="submitInviteOrAdd"
            />
          </template>
        </Dialog>

        <ConfirmDialog
          :open="removeTarget !== null"
          :title="removeTarget ? `Remove ${removeTarget.name || removeTarget.email}?` : 'Remove member?'"
          :description="`They will lose access to ${workspace?.name ?? 'this workspace'} immediately.`"
          confirm-label="Remove"
          tone="danger"
          :on-confirm="confirmRemoveMember"
          :on-error="(e) => { if (!handleWorkspaceError(e)) problem = formProblem(e).message }"
          @update:open="(v) => { if (!v) removeTarget = null }"
        />

        <ConfirmDialog
          :open="transferTarget !== null"
          :title="transferTarget ? `Transfer ownership to ${transferTarget.name || transferTarget.email}?` : 'Transfer ownership?'"
          :description="`In one step, ${transferTarget?.name || transferTarget?.email || 'this member'} becomes Owner of ${workspace?.name ?? 'this workspace'} and your role becomes Administrator.`"
          confirm-label="Transfer ownership"
          tone="danger"
          :on-confirm="confirmTransfer"
          :on-error="(e) => { if (!handleWorkspaceError(e)) problem = formProblem(e).message }"
          @update:open="(v) => { if (!v) transferTarget = null }"
        />
      </Stack>
    </Page>
  </AppFrame>
</template>
