// The workspace this tab shows (docs/workspaces.md). Until crm-ui-v13's
// switcher, a tab opens on the account's current workspace: openWorkspace
// reads it once and points every call of the client at it with
// setBase('/w/<id>'), and AppFrame draws a page's content only after that,
// so no call goes out unscoped. useWorkspaceLive reads the workspace's
// stream, the one the server keeps per workspace in place of /api/live
// (live-stream.ts).
import { onMounted, onScopeDispose, ref } from 'vue'
import { sessionEnded } from '@weft/ui'
import { api, ApiError, setBase, type View } from './.weft-types/api.ts'
import { connectWorkspaceLive, type StreamLike } from './live-stream.ts'

/** The workspace the tab shows, once known. */
export const workspace = ref<View | null>(null)
/** Why the tab shows none: the account belongs to no workspace, or the read failed. */
export const workspaceProblem = ref('')

let opening: Promise<View | null> | null = null

/** Opens the tab on the account's current workspace, once per page. */
export function openWorkspace(): Promise<View | null> {
  opening ??= (async () => {
    try {
      const v = await api.workspaces.current()
      setBase(`/w/${v.id}`)
      workspace.value = v
      return v
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) void sessionEnded()
      else if (e instanceof ApiError && e.status === 403) workspaceProblem.value = 'You belong to no workspace yet; ask an administrator of one to add you.'
      else workspaceProblem.value = e instanceof Error ? e.message : String(e)
      opening = null
      return null
    }
  })()
  return opening
}

/** Calls on as the tab's data must be read again: after each change to one of resources in the tab's workspace, and on every connect of the stream, which does not replay what a tab missed while away. */
export function useWorkspaceLive(resources: string[], on: () => void): void {
  let stop: (() => void) | null = null
  let gone = false
  onMounted(async () => {
    const v = await openWorkspace()
    if (!v || gone) return
    // The live stream is the one call the typed client cannot make: it is
    // a server-sent event stream, which only EventSource reads.
    stop = connectWorkspaceLive((url) => new EventSource(url) as unknown as StreamLike, v.id, resources, on)
  })
  onScopeDispose(() => {
    gone = true
    stop?.()
  })
}
