import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')

test('agreed crm-ui v13 pages exist for sidebar, header tools and settings', () => {
  const requiredPages = [
    'web/pages/index.vue',
    'web/pages/pipeline/index.vue',
    'web/pages/deals/index.vue',
    'web/pages/deals/[id].vue',
    'web/pages/companies/index.vue',
    'web/pages/companies/[id].vue',
    'web/pages/contacts/index.vue',
    'web/pages/contacts/[id].vue',
    'web/pages/activities/index.vue',
    'web/pages/activities/[id].vue',
    'web/pages/members.vue',
    'web/pages/integrations.vue',
    'web/pages/notifications.vue',
    'web/pages/settings.vue',
    'web/pages/help.vue',
  ]
  for (const rel of requiredPages) {
    assert.equal(fs.existsSync(path.join(root, rel)), true, `missing page ${rel}`)
  }
})

test('Juniper CRM stylesheet defines light/dark tokens, regular-weight board heading, and narrow header wrap', () => {
  const css = fs.readFileSync(path.join(root, 'web/styles/app.css'), 'utf8')
  assert.match(css, /#ba264e/i, 'light berry primary token')
  assert.match(css, /#ff91ab/i, 'dark berry primary token')
  assert.match(css, /data-weft-scheme="dark"/, 'dark scheme selector')
  assert.match(css, /crm-board-heading[\s\S]*?font-weight:\s*var\(--weft-weight-body,\s*400\)/, 'regular-weight board heading from crm-ui v13')
  assert.match(css, /@media\s*\(max-width:\s*639\.98px\)[\s\S]*?\.weft-app-shell__header[\s\S]*?flex-wrap:\s*wrap/, 'narrow header wraps without horizontal overflow')
})

test('signed-in components use workspace live stream and workspace role gating rather than app-wide live topics', () => {
  const dir = path.join(root, 'web/components')
  for (const file of fs.readdirSync(dir).filter((f) => f.endsWith('.vue'))) {
    const src = fs.readFileSync(path.join(dir, file), 'utf8')
    assert.doesNotMatch(src, /\blive="(?:companies|contacts|deals|activities)"/, `${file} still uses unscoped DataTable live prop`)
    assert.doesNotMatch(src, /\buseLive\s*\(/, `${file} still uses unscoped useLive()`)
  }
})

test('workspace state selects by URL query, then tab sessionStorage, then server current, and isolates switches', async () => {
  const wsMod = await import('../web/workspace-core.ts')
  const bases = []
  const selected = []
  const streams = []
  let clearedCount = 0

  class FakeEventSource {
    constructor(url) {
      this.url = url
      this.closed = false
      this.listeners = new Map()
      streams.push(this)
    }
    addEventListener(type, fn) {
      const list = this.listeners.get(type) ?? []
      list.push(fn)
      this.listeners.set(type, list)
    }
    emit(type, payload) {
      for (const fn of this.listeners.get(type) ?? []) {
        fn({ data: JSON.stringify(payload) })
      }
    }
    close() {
      this.closed = true
    }
  }

  const sessionStore = new Map()
  const storage = {
    getItem: (k) => sessionStore.get(k) ?? null,
    setItem: (k, v) => sessionStore.set(k, String(v)),
    removeItem: (k) => sessionStore.delete(k),
  }

  let listAnswer = [
    { id: 1, name: 'Main', role: 'viewer', current: true },
    { id: 2, name: 'Juniper Sales', role: 'owner', current: false },
  ]

  const ctl = wsMod.createWorkspaceController({
    list: async () => listAnswer,
    select: async (id) => {
      selected.push(id)
      const found = listAnswer.find((w) => w.id === id)
      if (!found) throw Object.assign(new Error('Forbidden'), { status: 403 })
      return { ...found, current: true }
    },
    create: async ({ name }) => {
      const made = { id: 3, name, role: 'owner', current: false }
      listAnswer = [...listAnswer, made]
      return made
    },
    update: async (id, { name }) => {
      listAnswer = listAnswer.map((w) => (w.id === id ? { ...w, name } : w))
      return listAnswer.find((w) => w.id === id)
    },
    setBase: (url) => bases.push(url),
    storage,
    createEventSource: (url) => new FakeEventSource(url),
  })

  ctl.onClear(() => {
    clearedCount++
  })

  // 1. URL ?workspace=2 overrides server current (1), sets /w/2 before resolving.
  const first = await ctl.open('?workspace=2')
  assert.equal(first?.id, 2)
  assert.equal(bases.at(-1), '/w/2')
  assert.equal(storage.getItem('crm:workspace'), '2')
  assert.equal(streams.length, 1)
  assert.equal(streams[0].url, '/api/workspaces/live?workspace=2')

  // 2. Subsequent tab navigation with no ?workspace= keeps tab sessionStorage (2), even while server current is 1.
  const secondCtl = wsMod.createWorkspaceController({
    list: async () => listAnswer,
    select: async (id) => listAnswer.find((w) => w.id === id),
    create: async () => listAnswer[0],
    update: async () => listAnswer[0],
    setBase: (url) => bases.push(url),
    storage,
    createEventSource: (url) => new FakeEventSource(url),
  })
  const kept = await secondCtl.open('')
  assert.equal(kept?.id, 2)

  // 3. Switching workspace increments epoch (dropping stale answers), closes old stream, clears caches, and steps detail path up.
  const staleEpoch = ctl.epoch.value
  const switched = await ctl.switchTo(1, '/deals/42')
  assert.equal(switched.workspace?.id, 1)
  assert.equal(switched.redirectTo, '/deals')
  assert.notEqual(ctl.epoch.value, staleEpoch)
  assert.equal(streams[0].closed, true)
  assert.equal(clearedCount >= 1, true)
  assert.equal(bases.at(-1), '/w/1')
  assert.deepEqual(selected, [1])
  assert.equal(streams.at(-1).url, '/api/workspaces/live?workspace=1')

  // 4. Live events invoke listeners only for matching workspace_id and resource.
  let dealHits = 0
  const off = ctl.subscribeLive(['deals'], () => {
    dealHits++
  })
  streams.at(-1).emit('change', { workspace_id: 2, resource: 'deals', action: 'updated', id: 9 })
  assert.equal(dealHits, 0, 'ignores event from another workspace')
  streams.at(-1).emit('change', { workspace_id: 1, resource: 'contacts', action: 'created', id: 4 })
  assert.equal(dealHits, 0, 'ignores unwatched resource')
  streams.at(-1).emit('change', { workspace_id: 1, resource: 'deals', action: 'updated', id: 9 })
  assert.equal(dealHits, 1, 'delivers matching workspace + resource event')
  off()

  // 5. Membership revocation recovery clears base, reloads list, and falls back to remaining workspace or empty state.
  listAnswer = [{ id: 2, name: 'Juniper Sales', role: 'member', current: true }]
  const recovered = await ctl.recover()
  assert.equal(recovered?.id, 2)
  assert.equal(bases.includes(''), true, 'clears base before unprefixed workspace reload')
  assert.equal(bases.at(-1), '/w/2')

  listAnswer = []
  const noneLeft = await ctl.recover()
  assert.equal(noneLeft, null)
  assert.equal(bases.at(-1), '')
})

test('workspace role permissions enforce viewer, member, administrator and owner rules', async () => {
  const { canRole, assignableRoles, canManageMember } = await import('../web/workspace-core.ts')

  assert.equal(canRole('viewer', 'read'), true)
  assert.equal(canRole('viewer', 'create'), false)
  assert.equal(canRole('viewer', 'edit'), false)
  assert.equal(canRole('viewer', 'delete'), false)
  assert.equal(canRole('viewer', 'manageMembers'), false)

  assert.equal(canRole('member', 'create'), true)
  assert.equal(canRole('member', 'edit'), true)
  assert.equal(canRole('member', 'delete'), false)
  assert.equal(canRole('member', 'renameWorkspace'), false)
  assert.equal(canRole('member', 'manageMembers'), false)

  assert.equal(canRole('administrator', 'delete'), true)
  assert.equal(canRole('administrator', 'renameWorkspace'), true)
  assert.equal(canRole('administrator', 'manageMembers'), true)
  assert.deepEqual(assignableRoles('administrator'), ['viewer', 'member'])

  assert.deepEqual(assignableRoles('owner'), ['viewer', 'member', 'administrator', 'owner'])

  // Self and last-owner safeguards, plus admin cannot touch admin/owner.
  assert.equal(canManageMember('administrator', 10, { user_id: 20, role: 'member' }, 2), true)
  assert.equal(canManageMember('administrator', 10, { user_id: 20, role: 'administrator' }, 2), false)
  assert.equal(canManageMember('administrator', 10, { user_id: 20, role: 'owner' }, 2), false)
  assert.equal(canManageMember('owner', 10, { user_id: 10, role: 'owner' }, 2), false, 'never self')
  assert.equal(canManageMember('owner', 10, { user_id: 20, role: 'owner' }, 1), false, 'never sole owner')
  assert.equal(canManageMember('owner', 10, { user_id: 20, role: 'owner' }, 2), true, 'allowed when 2 owners exist')
})

test('notifications classify overdue and due-today open activities and link to the workspace', async () => {
  const { classifyAgendaAndNotifications } = await import('../web/notifications.ts')
  const now = new Date('2026-12-05T10:00:00Z')
  const items = [
    { id: 1, kind: 'call', subject: 'Call Elena', due_at: '2026-12-05T09:30:00Z', done: false, contact: { id: 3, name: 'Elena Marin' }, deal: { id: 8, name: 'Annual renewal' } },
    { id: 2, kind: 'email', subject: 'Yesterday follow-up', due_at: '2026-12-04T14:00:00Z', done: false, contact: null, deal: null },
    { id: 3, kind: 'meeting', subject: 'Completed call', due_at: '2026-12-05T08:00:00Z', done: true, contact: null, deal: null },
    { id: 4, kind: 'note', subject: 'Next week check-in', due_at: '2026-12-12T12:00:00Z', done: false, contact: null, deal: null },
  ]
  const out = classifyAgendaAndNotifications(items, 7, 'Juniper Sales', now)
  assert.equal(out.dueCount, 2, 'overdue + due today open activities')
  assert.equal(out.agenda.some((a) => a.id === 1 && a.href === '/activities/1?workspace=7'), true)
  assert.equal(out.notifications.some((n) => n.id === 'act-2' && n.overdue === true && n.href === '/activities/2?workspace=7'), true)
  assert.equal(out.notifications.some((n) => n.id === 'act-3'), false, 'completed activities excluded')
})
