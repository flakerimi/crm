// The workspace's live stream as a tab reads it: run with pnpm test:web.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { connectWorkspaceLive, type StreamLike } from './live-stream.ts'

class FakeStream implements StreamLike {
  url: string
  closed = false
  listeners = new Map<string, ((ev: { data: string }) => void)[]>()
  constructor(url: string) {
    this.url = url
  }
  addEventListener(type: string, fn: (ev: { data: string }) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  close() {
    this.closed = true
  }
  emit(type: string, data = '{}') {
    for (const fn of this.listeners.get(type) ?? []) fn({ data })
  }
}

function open(resources: string[]) {
  const streams: FakeStream[] = []
  let reads = 0
  const stop = connectWorkspaceLive((url) => {
    const s = new FakeStream(url)
    streams.push(s)
    return s
  }, 3, resources, () => reads++)
  return { stream: streams[0], reads: () => reads, stop }
}

test('it streams the tab workspace alone', () => {
  const { stream } = open(['deals'])
  assert.equal(stream.url, '/api/workspaces/live?workspace=3')
})

test('a change to a resource it reads, in its workspace, reads again', () => {
  const { stream, reads } = open(['deals', 'activities'])
  stream.emit('change', '{"workspace_id":3,"resource":"deals","action":"updated","id":7}')
  stream.emit('change', '{"workspace_id":3,"resource":"companies","action":"updated","id":7}')
  stream.emit('change', '{"workspace_id":4,"resource":"deals","action":"updated","id":7}')
  stream.emit('change', 'not json')
  assert.equal(reads(), 1)
})

test('ready after a drop reads again with no change event, since the stream does not replay', () => {
  const { stream, reads } = open(['deals'])
  stream.emit('ready')
  const before = reads()
  stream.emit('error')
  stream.emit('ready')
  assert.equal(reads(), before + 1)
})

test('stop closes the stream', () => {
  const { stream, stop } = open(['deals'])
  stop()
  assert.equal(stream.closed, true)
})
