// Browser binding for the tab's workspace state, permissions, invitations and live stream.
// Connects workspace-core.ts to the typed client in .weft-types/api.ts.
import { computed, onMounted, onScopeDispose } from 'vue'
import { sessionEnded } from '@weft/ui'
import { api, ApiError, setBase } from './.weft-types/api.ts'
import {
  assignableRoles,
  canManageMember,
  canRevokeInvitation,
  canRole,
  canTransferOwnership,
  clearInvitationToken,
  completeInvitationJoin,
  createWorkspaceController,
  invitationStep,
  readInvitationToken,
  type EventSourceLike,
  type InvitationStep,
  type JoinFlowOutcome,
  type WorkspaceAction,
  type WorkspaceChange,
  type WorkspaceInvitation,
  type WorkspaceInvitationView,
  type WorkspaceMember,
  type WorkspaceRole,
  type WorkspaceView,
} from './workspace-core.ts'

export {
  assignableRoles,
  canManageMember,
  canRevokeInvitation,
  canRole,
  canTransferOwnership,
  clearInvitationToken,
  completeInvitationJoin,
  invitationStep,
  readInvitationToken,
  type InvitationStep,
  type JoinFlowOutcome,
  type WorkspaceAction,
  type WorkspaceChange,
  type WorkspaceInvitation,
  type WorkspaceInvitationView,
  type WorkspaceMember,
  type WorkspaceRole,
  type WorkspaceView,
}

interface WorkspacesClient {
  list(): Promise<WorkspaceView[]>
  select(id: number): Promise<WorkspaceView>
  create(body: { name: string }): Promise<WorkspaceView>
  update(id: number, body: { name?: string }): Promise<WorkspaceView>
  members(id: number): Promise<WorkspaceMember[]>
  addMember(id: number, body: { email: string; role: WorkspaceRole }): Promise<WorkspaceMember>
  updateMember(id: number, user_id: number, body: { role?: WorkspaceRole }): Promise<WorkspaceMember>
  removeMember(id: number, user_id: number): Promise<void>
  invitations?(id: number): Promise<WorkspaceInvitation[]>
  invite?(id: number, body: { email: string; role: WorkspaceRole }): Promise<WorkspaceInvitation>
  revokeInvitation?(id: number, invitation_id: number): Promise<void>
  invitation?(body: { token: string }): Promise<WorkspaceInvitationView>
  accept?(body: { token: string }): Promise<WorkspaceView>
  acceptNew?(body: { token: string; password: string; name: string }): Promise<WorkspaceView>
  transfer?(id: number, body: { user_id: number }): Promise<WorkspaceMember[]>
}

function client(): WorkspacesClient | null {
  const maybe = (api as unknown as { workspaces?: WorkspacesClient }).workspaces
  return maybe ?? null
}

const fallbackView: WorkspaceView = { id: 1, name: 'Main', role: 'owner', current: true }

const inBrowser = () => typeof window !== 'undefined'

const controller = createWorkspaceController({
  async list() {
    const ws = client()
    if (!ws) return [fallbackView]
    return ws.list()
  },
  async select(id) {
    const ws = client()
    if (!ws) return { ...fallbackView, id }
    return ws.select(id)
  },
  async create(body) {
    const ws = client()
    if (!ws) throw new Error('Workspaces API is not available.')
    return ws.create(body)
  },
  async update(id, body) {
    const ws = client()
    if (!ws) throw new Error('Workspaces API is not available.')
    return ws.update(id, body)
  },
  setBase(url) {
    if (client()) setBase(url)
  },
  storage: inBrowser() ? window.sessionStorage : null,
  createEventSource:
    inBrowser() && typeof EventSource !== 'undefined'
      ? (url) => (client() ? (new EventSource(url) as unknown as EventSourceLike) : { addEventListener() {}, close() {} })
      : null,
  onUnauthorized: () => {
    void sessionEnded()
  },
})

export const workspaces = controller.workspaces
export const workspace = controller.workspace
export const workspaceProblem = controller.problem
export const workspaceLoading = controller.loading
export const workspaceEpoch = controller.epoch
export const recentWorkspaceEvents = controller.recentEvents

export function openWorkspace(): Promise<WorkspaceView | null> {
  if (!inBrowser()) return Promise.resolve(null)
  return controller.open(window.location.search)
}

export async function switchWorkspace(id: number): Promise<void> {
  if (!inBrowser()) return
  const { redirectTo } = await controller.switchTo(id, window.location.pathname)
  // Drop a one-time ?workspace= parameter once the user explicitly switches.
  if (window.location.search.includes('workspace=')) {
    const params = new URLSearchParams(window.location.search)
    params.delete('workspace')
    const nextSearch = params.toString()
    const targetPath = redirectTo ?? window.location.pathname
    window.history.replaceState(window.history.state, '', `${targetPath}${nextSearch ? `?${nextSearch}` : ''}`)
    if (redirectTo && redirectTo !== window.location.pathname) {
      window.location.assign(redirectTo)
      return
    }
  } else if (redirectTo && redirectTo !== window.location.pathname) {
    window.location.assign(redirectTo)
  }
}

export const createWorkspace = (name: string) => controller.createWorkspace(name)
export const renameWorkspace = (id: number, name: string) => controller.renameWorkspace(id, name)
export const refreshWorkspaces = () => controller.refreshList()
export const recoverWorkspace = () => controller.recover()
export const onWorkspaceClear = (fn: () => void) => controller.onClear(fn)

export function canInWorkspace(action: WorkspaceAction): boolean {
  return canRole(workspace.value?.role, action)
}

export function useWorkspace() {
  const can = (action: WorkspaceAction) => canRole(workspace.value?.role, action)
  const role = computed(() => workspace.value?.role ?? '')
  return {
    workspaces,
    workspace,
    problem: workspaceProblem,
    loading: workspaceLoading,
    epoch: workspaceEpoch,
    role,
    can,
    open: openWorkspace,
    switchTo: switchWorkspace,
    create: createWorkspace,
    rename: renameWorkspace,
    recover: recoverWorkspace,
  }
}

/** Handles API errors on workspace-scoped routes: 401 ends session, 403 recovers from revoked membership. */
export function handleWorkspaceError(e: unknown): boolean {
  if (e instanceof ApiError && e.status === 401) {
    void sessionEnded()
    return true
  }
  if (e instanceof ApiError && e.status === 403 && client()) {
    void controller.recover()
    return true
  }
  return false
}

/** Subscribes a mounted component to the active workspace's SSE stream for `resources`. */
export function useWorkspaceLive(resources: string[], on: (ev?: WorkspaceChange) => void): void {
  if (!inBrowser()) return
  let off: (() => void) | undefined
  onMounted(async () => {
    await openWorkspace()
    off = controller.subscribeLive(resources, on)
  })
  onScopeDispose(() => {
    off?.()
  })
}

export async function listWorkspaceMembers(workspaceId: number): Promise<WorkspaceMember[]> {
  const ws = client()
  if (!ws) return []
  return ws.members(workspaceId)
}

export async function addWorkspaceMember(workspaceId: number, email: string, role: WorkspaceRole): Promise<WorkspaceMember> {
  const ws = client()
  if (!ws) throw new Error('Workspaces API is not available.')
  return ws.addMember(workspaceId, { email, role })
}

export async function updateWorkspaceMember(workspaceId: number, userId: number, role: WorkspaceRole): Promise<WorkspaceMember> {
  const ws = client()
  if (!ws) throw new Error('Workspaces API is not available.')
  return ws.updateMember(workspaceId, userId, { role })
}

export async function removeWorkspaceMember(workspaceId: number, userId: number): Promise<void> {
  const ws = client()
  if (!ws) throw new Error('Workspaces API is not available.')
  return ws.removeMember(workspaceId, userId)
}

export function hasWorkspaceInvitations(): boolean {
  return typeof client()?.invitations === 'function'
}

export function hasWorkspaceTransfer(): boolean {
  return typeof client()?.transfer === 'function'
}

export async function listWorkspaceInvitations(workspaceId: number): Promise<WorkspaceInvitation[]> {
  const ws = client()
  if (!ws?.invitations) return []
  return ws.invitations(workspaceId)
}

export async function inviteWorkspaceMember(workspaceId: number, email: string, role: WorkspaceRole): Promise<WorkspaceInvitation> {
  const ws = client()
  if (!ws?.invite) throw new Error('Workspace invitations are not available.')
  return ws.invite(workspaceId, { email, role })
}

export async function revokeWorkspaceInvitation(workspaceId: number, invitationId: number): Promise<void> {
  const ws = client()
  if (!ws?.revokeInvitation) throw new Error('Workspace invitations are not available.')
  return ws.revokeInvitation(workspaceId, invitationId)
}

export async function transferWorkspaceOwnership(workspaceId: number, userId: number): Promise<WorkspaceMember[]> {
  const ws = client()
  if (!ws?.transfer) throw new Error('Ownership transfer is not available.')
  const members = await ws.transfer(workspaceId, { user_id: userId })
  await controller.refreshList()
  return members
}

export async function lookupWorkspaceInvitation(token: string): Promise<WorkspaceInvitationView> {
  const ws = client()
  if (!ws?.invitation) throw new Error('Workspace invitations are not available.')
  setBase('')
  return ws.invitation({ token })
}

export async function acceptWorkspaceInvitation(token: string): Promise<WorkspaceView> {
  const ws = client()
  if (!ws?.accept) throw new Error('Workspace invitations are not available.')
  setBase('')
  return ws.accept({ token })
}

export async function joinWorkspaceInvitation(token: string, password: string, name: string): Promise<WorkspaceView> {
  const ws = client()
  if (!ws?.acceptNew) throw new Error('Workspace invitations are not available.')
  setBase('')
  return ws.acceptNew({ token, password, name })
}
