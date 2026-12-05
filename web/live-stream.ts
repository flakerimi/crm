// The workspace's live stream as a tab reads it, apart from Vue so that it
// is tested alone (live-stream.test.ts). The stream does not replay what it
// sent while a tab was away, so every ready, the first and each one after
// EventSource reconnects, reads the data again; each change to a resource
// the tab shows, in its workspace, reads it again too.

/** What connectWorkspaceLive needs of an EventSource. */
export interface StreamLike {
  addEventListener(type: string, fn: (ev: { data: string }) => void): void
  close(): void
}

/** Opens workspace ws's stream with open, calls read as the data must be read again, and returns what closes it. */
export function connectWorkspaceLive(open: (url: string) => StreamLike, ws: number, resources: string[], read: () => void): () => void {
  const source = open(`/api/workspaces/live?workspace=${encodeURIComponent(String(ws))}`)
  source.addEventListener('ready', () => read())
  source.addEventListener('change', (ev) => {
    try {
      const c = JSON.parse(ev.data) as { workspace_id?: unknown; resource?: unknown }
      if (c.workspace_id === ws && typeof c.resource === 'string' && resources.includes(c.resource)) read()
    } catch {
      // not a change this tab reads
    }
  })
  return () => source.close()
}
