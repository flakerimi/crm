// Pure workspace state, role rules, invitation flow and live-stream coordination (docs/ui.md).
// Kept free of generated-client imports so tests exercise tab isolation,
// switching, a refresh on every ready, role ceilings, invitations and recovery directly.
import { ref, type Ref } from 'vue'

export type WorkspaceRole = 'owner' | 'administrator' | 'member' | 'viewer'
export type WorkspaceAction = 'read' | 'create' | 'edit' | 'delete' | 'renameWorkspace' | 'manageMembers'

export interface WorkspaceView {
  id: number
  name: string
  role: string
  current: boolean
}

export interface WorkspaceMember {
  user_id: number
  email: string
  name: string
  role: string
}

export interface WorkspaceInvitation {
  id: number
  email: string
  role: string
  invited_by: string
  expires_at: string
  state: string
}

export interface WorkspaceInvitationView {
  workspace: string
  email: string
  role: string
  has_account: boolean
}

export interface WorkspaceChange {
  workspace_id: number
  resource: string
  action: string
  id: number
}

export interface StorageLike {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

export interface EventSourceLike {
  addEventListener(type: string, listener: (event: { data?: unknown }) => void): void
  close(): void
  onerror?: (() => void) | null
}

export interface WorkspaceDeps {
  list(): Promise<WorkspaceView[]>
  select(id: number): Promise<WorkspaceView>
  create(body: { name: string }): Promise<WorkspaceView>
  update(id: number, body: { name: string }): Promise<WorkspaceView>
  setBase(url: string): void
  storage?: StorageLike | null
  createEventSource?: ((url: string) => EventSourceLike) | null
  onUnauthorized?: () => void
}

export const WORKSPACE_STORAGE_KEY = 'crm:workspace'
export const INVITATION_STORAGE_KEY = 'crm:invitation_token'

export function canRole(role: string | null | undefined, action: WorkspaceAction): boolean {
  switch (role) {
    case 'owner':
    case 'administrator':
      return true
    case 'member':
      return action === 'read' || action === 'create' || action === 'edit'
    case 'viewer':
      return action === 'read'
    default:
      return false
  }
}

export function assignableRoles(actorRole: string | null | undefined): WorkspaceRole[] {
  if (actorRole === 'owner') return ['viewer', 'member', 'administrator', 'owner']
  if (actorRole === 'administrator') return ['viewer', 'member']
  return []
}

export function canManageMember(
  actorRole: string | null | undefined,
  actorUserId: number | null | undefined,
  target: { user_id: number; role: string },
  ownerCount: number,
): boolean {
  if (!canRole(actorRole, 'manageMembers')) return false
  if (actorUserId != null && target.user_id === actorUserId) return false
  if (actorRole === 'administrator') {
    return target.role === 'viewer' || target.role === 'member'
  }
  if (actorRole === 'owner') {
    if (target.role === 'owner' && ownerCount <= 1) return false
    return true
  }
  return false
}

export function canRevokeInvitation(actorRole: string | null | undefined, invitation: { role: string; state: string }): boolean {
  if (invitation.state !== 'pending') return false
  if (actorRole === 'owner') return true
  if (actorRole === 'administrator') return invitation.role === 'viewer' || invitation.role === 'member'
  return false
}

export function canTransferOwnership(
  actorRole: string | null | undefined,
  actorUserId: number | null | undefined,
  target: { user_id: number },
): boolean {
  return actorRole === 'owner' && actorUserId != null && target.user_id !== actorUserId
}

export function readInvitationToken(hash: string, storage?: StorageLike | null): string {
  const cleaned = hash.startsWith('#') ? hash.slice(1) : hash
  const fromHash = new URLSearchParams(cleaned).get('token')?.trim() ?? ''
  if (fromHash) {
    storage?.setItem(INVITATION_STORAGE_KEY, fromHash)
    return fromHash
  }
  return storage?.getItem(INVITATION_STORAGE_KEY)?.trim() ?? ''
}

export function clearInvitationToken(storage?: StorageLike | null): void {
  storage?.removeItem(INVITATION_STORAGE_KEY)
}

export type InvitationStep = 'accept' | 'sign_in' | 'switch_account' | 'join'

export function invitationStep(info: WorkspaceInvitationView, signedInEmail: string | null | undefined): InvitationStep {
  if (!info.has_account) return 'join'
  const current = signedInEmail?.trim().toLowerCase() ?? ''
  if (!current) return 'sign_in'
  if (current === info.email.trim().toLowerCase()) return 'accept'
  return 'switch_account'
}

export interface JoinFlowDeps {
  join(input: { token: string; password: string; name: string }): Promise<WorkspaceView>
  login(input: { email: string; password: string }): Promise<unknown>
  logout?: () => Promise<unknown>
  storage?: StorageLike | null
}

export type JoinFlowOutcome =
  | { status: 'signed_in'; workspace: WorkspaceView; nextUrl: string }
  | { status: 'login_required'; workspace: WorkspaceView; loginUrl: string; message: string }

export async function completeInvitationJoin(
  deps: JoinFlowDeps,
  params: { token: string; email: string; password: string; name: string; hadSession: boolean },
): Promise<JoinFlowOutcome> {
  const joined = await deps.join({
    token: params.token,
    password: params.password,
    name: params.name.trim(),
  })
  clearInvitationToken(deps.storage)
  const target = `/?workspace=${encodeURIComponent(String(joined.id))}`
  try {
    if (params.hadSession && deps.logout) {
      await deps.logout().catch(() => {})
    }
    await deps.login({ email: params.email, password: params.password })
    return { status: 'signed_in', workspace: joined, nextUrl: target }
  } catch (err) {
    const reason = err instanceof Error && err.message ? err.message : 'Automatic sign-in did not complete.'
    return {
      status: 'login_required',
      workspace: joined,
      loginUrl: `/login?next=${encodeURIComponent(target)}`,
      message: `${reason} Your account and membership in ${joined.name} are ready — sign in with your email and password.`,
    }
  }
}

export function stepUpDetailPath(pathname: string): string | null {
  const match = /^\/(companies|contacts|deals|activities)\/[^/]+\/?$/.exec(pathname)
  return match ? `/${match[1]}` : null
}

function parsePositiveId(raw: string | null | undefined): number | null {
  if (!raw || !/^[1-9][0-9]*$/.test(raw.trim())) return null
  const n = Number(raw.trim())
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

function statusOf(err: unknown): number {
  if (typeof err === 'object' && err !== null && 'status' in err && typeof (err as { status: unknown }).status === 'number') {
    return (err as { status: number }).status
  }
  return 0
}

export interface WorkspaceController {
  workspaces: Ref<WorkspaceView[]>
  workspace: Ref<WorkspaceView | null>
  problem: Ref<string>
  loading: Ref<boolean>
  epoch: Ref<number>
  recentEvents: Ref<WorkspaceChange[]>
  open(searchQuery?: string): Promise<WorkspaceView | null>
  refreshList(): Promise<WorkspaceView[]>
  switchTo(id: number, currentPathname?: string): Promise<{ workspace: WorkspaceView | null; redirectTo: string | null }>
  createWorkspace(name: string): Promise<WorkspaceView>
  renameWorkspace(id: number, name: string): Promise<WorkspaceView>
  recover(): Promise<WorkspaceView | null>
  subscribeLive(resources: string[], on: (ev: WorkspaceChange) => void): () => void
  onClear(fn: () => void): () => void
  dispose(): void
}

export function createWorkspaceController(deps: WorkspaceDeps): WorkspaceController {
  const workspaces = ref<WorkspaceView[]>([])
  const workspace = ref<WorkspaceView | null>(null)
  const problem = ref('')
  const loading = ref(true)
  const epoch = ref(0)
  const recentEvents = ref<WorkspaceChange[]>([])

  const listeners = new Set<{ resources: string[]; on: (ev: WorkspaceChange) => void }>()
  const clearHandlers = new Set<() => void>()
  let source: EventSourceLike | null = null
  let opening: Promise<WorkspaceView | null> | null = null

  function closeStream() {
    source?.close()
    source = null
  }

  function runClear() {
    recentEvents.value = []
    for (const fn of [...clearHandlers]) fn()
  }

  function connectStream(wsId: number) {
    closeStream()
    if (!deps.createEventSource) return
    const es = deps.createEventSource(`/api/workspaces/live?workspace=${encodeURIComponent(String(wsId))}`)
    source = es
    es.addEventListener('ready', () => {
      if (source !== es || workspace.value?.id !== wsId) return
      // Every connect sends ready with no replay: a view that loaded before
      // the stream connected, or while it was down, reads again.
      const synthetic: WorkspaceChange = { workspace_id: wsId, resource: '*', action: 'ready', id: 0 }
      for (const l of [...listeners]) l.on(synthetic)
    })
    es.addEventListener('change', (ev) => {
      if (source !== es || typeof ev.data !== 'string') return
      try {
        const parsed = JSON.parse(ev.data) as WorkspaceChange
        if (parsed.workspace_id !== wsId || workspace.value?.id !== wsId) return
        recentEvents.value = [parsed, ...recentEvents.value].slice(0, 20)
        for (const l of [...listeners]) {
          if (l.resources.includes('*') || l.resources.includes(parsed.resource)) {
            l.on(parsed)
          }
        }
      } catch {
        // Ignore malformed event payloads.
      }
    })
  }

  function applyActive(chosen: WorkspaceView) {
    deps.storage?.setItem(WORKSPACE_STORAGE_KEY, String(chosen.id))
    deps.setBase(`/w/${chosen.id}`)
    workspace.value = chosen
    problem.value = ''
    connectStream(chosen.id)
  }

  function pickInitial(list: WorkspaceView[], searchQuery?: string): WorkspaceView | null {
    if (list.length === 0) return null
    const queryId = searchQuery ? parsePositiveId(new URLSearchParams(searchQuery).get('workspace')) : null
    if (queryId !== null) {
      const fromQuery = list.find((w) => w.id === queryId)
      if (fromQuery) return fromQuery
    }
    const storedId = parsePositiveId(deps.storage?.getItem(WORKSPACE_STORAGE_KEY))
    if (storedId !== null) {
      const fromStorage = list.find((w) => w.id === storedId)
      if (fromStorage) return fromStorage
    }
    return list.find((w) => w.current) ?? list[0] ?? null
  }

  async function loadAndPick(searchQuery?: string): Promise<WorkspaceView | null> {
    loading.value = true
    try {
      deps.setBase('')
      const list = await deps.list()
      workspaces.value = list
      const chosen = pickInitial(list, searchQuery)
      if (!chosen) {
        closeStream()
        deps.storage?.removeItem(WORKSPACE_STORAGE_KEY)
        deps.setBase('')
        workspace.value = null
        problem.value = 'You belong to no workspace yet; ask a workspace administrator to add you.'
        return null
      }
      applyActive(chosen)
      appliedQuery = searchQuery
      return chosen
    } catch (e) {
      const st = statusOf(e)
      if (st === 401) deps.onUnauthorized?.()
      else problem.value = e instanceof Error ? e.message : String(e)
      return null
    } finally {
      loading.value = false
    }
  }

  // The URL query this tab has already chosen by: a page's views each open the
  // workspace, and the same query must not drop the base, list again and
  // reconnect the stream for every one of them, nor undo a later switch.
  let appliedQuery: string | undefined

  function open(searchQuery?: string): Promise<WorkspaceView | null> {
    if (workspace.value && (!searchQuery || searchQuery === appliedQuery)) return Promise.resolve(workspace.value)
    opening ??= loadAndPick(searchQuery).finally(() => {
      opening = null
    })
    return opening
  }

  async function refreshList(): Promise<WorkspaceView[]> {
    const list = await deps.list()
    workspaces.value = list
    if (workspace.value) {
      const updated = list.find((w) => w.id === workspace.value?.id)
      if (updated) workspace.value = updated
    }
    return list
  }

  async function switchTo(id: number, currentPathname = '/'): Promise<{ workspace: WorkspaceView | null; redirectTo: string | null }> {
    epoch.value++
    closeStream()
    runClear()
    let target = workspaces.value.find((w) => w.id === id) ?? null
    if (!target) {
      const list = await deps.list()
      workspaces.value = list
      target = list.find((w) => w.id === id) ?? null
    }
    if (!target) {
      const recovered = await recover()
      return { workspace: recovered, redirectTo: stepUpDetailPath(currentPathname) }
    }
    applyActive(target)
    try {
      const saved = await deps.select(target.id)
      workspaces.value = workspaces.value.map((w) => ({ ...w, current: w.id === saved.id }))
      if (workspace.value?.id === saved.id) workspace.value = saved
    } catch (e) {
      const st = statusOf(e)
      if (st === 401) deps.onUnauthorized?.()
      else if (st === 403) {
        const recovered = await recover()
        return { workspace: recovered, redirectTo: stepUpDetailPath(currentPathname) }
      }
    }
    return { workspace: workspace.value, redirectTo: stepUpDetailPath(currentPathname) }
  }

  async function createWorkspace(name: string): Promise<WorkspaceView> {
    const created = await deps.create({ name: name.trim() })
    await refreshList()
    await switchTo(created.id, '/')
    return created
  }

  async function renameWorkspace(id: number, name: string): Promise<WorkspaceView> {
    const updated = await deps.update(id, { name: name.trim() })
    workspaces.value = workspaces.value.map((w) => (w.id === id ? updated : w))
    if (workspace.value?.id === id) workspace.value = updated
    return updated
  }

  async function recover(): Promise<WorkspaceView | null> {
    epoch.value++
    closeStream()
    runClear()
    deps.storage?.removeItem(WORKSPACE_STORAGE_KEY)
    deps.setBase('')
    workspace.value = null
    return loadAndPick()
  }

  function subscribeLive(resources: string[], on: (ev: WorkspaceChange) => void): () => void {
    const entry = { resources, on }
    listeners.add(entry)
    return () => {
      listeners.delete(entry)
    }
  }

  function onClear(fn: () => void): () => void {
    clearHandlers.add(fn)
    return () => {
      clearHandlers.delete(fn)
    }
  }

  function dispose() {
    closeStream()
    listeners.clear()
    clearHandlers.clear()
  }

  return {
    workspaces,
    workspace,
    problem,
    loading,
    epoch,
    recentEvents,
    open,
    refreshList,
    switchTo,
    createWorkspace,
    renameWorkspace,
    recover,
    subscribeLive,
    onClear,
    dispose,
  }
}
