<script setup vapor lang="ts">
// Workspace-scoped search in the frame header (Cmd+K / Ctrl+K or button):
// jumps to any screen and searches companies, contacts, deals and activities
// in the active workspace, dropping stale answers and clearing on switch.
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'
import type { CommandGroup, CommandItem } from '@weft/ui'
import { api, type Activity, type Company, type Contact, type Deal } from '../.weft-types/api.ts'
import {
  canInWorkspace,
  handleWorkspaceError,
  onWorkspaceClear,
  workspace,
  workspaceEpoch,
} from '../workspace.ts'

const open = ref(false)
const term = ref('')
const companies = ref<Company[]>([])
const contacts = ref<Contact[]>([])
const deals = ref<Deal[]>([])
const activities = ref<Activity[]>([])
const looking = ref(false)

const pages: CommandItem[] = [
  { id: 'overview', label: 'Overview', icon: 'layout-dashboard', to: '/' },
  { id: 'pipeline', label: 'Pipeline', icon: 'kanban', to: '/pipeline' },
  { id: 'deals', label: 'Deals', icon: 'handshake', to: '/deals' },
  { id: 'companies', label: 'Companies', icon: 'building-2', to: '/companies' },
  { id: 'contacts', label: 'Contacts', icon: 'contact', to: '/contacts' },
  { id: 'activities', label: 'Activities', icon: 'list-checks', to: '/activities' },
  { id: 'members', label: 'Members', icon: 'users', to: '/members' },
  { id: 'integrations', label: 'Integrations', icon: 'plug', to: '/integrations' },
  { id: 'notifications', label: 'Notifications', icon: 'bell', to: '/notifications' },
  { id: 'settings', label: 'Settings', icon: 'settings', to: '/settings' },
  { id: 'help', label: 'Help', icon: 'circle-help', to: '/help' },
  { id: 'account', label: 'Profile', icon: 'user', to: '/account' },
]

const money = (v: number) => v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })
const fullName = (c: Contact) => [c.first_name, c.last_name].filter(Boolean).join(' ')
const searchLabel = computed(() => (workspace.value ? `Search ${workspace.value.name}` : 'Search workspace'))

const groups = computed<CommandGroup[]>(() => [
  { id: 'go', label: 'Go to', items: pages },
  {
    id: 'companies',
    label: 'Companies',
    ignoreFilter: true,
    items: companies.value.map((c) => ({ id: `company-${c.id}`, label: c.name, suffix: c.industry, icon: 'building-2', to: `/companies/${c.id}` })),
  },
  {
    id: 'contacts',
    label: 'Contacts',
    ignoreFilter: true,
    items: contacts.value.map((c) => ({ id: `contact-${c.id}`, label: fullName(c), suffix: c.company?.name ?? c.email, icon: 'contact', to: `/contacts/${c.id}` })),
  },
  {
    id: 'deals',
    label: 'Deals',
    ignoreFilter: true,
    items: deals.value.map((d) => ({ id: `deal-${d.id}`, label: d.title, suffix: `${money(d.amount)}, ${d.stage}`, icon: 'handshake', to: `/deals/${d.id}` })),
  },
  {
    id: 'activities',
    label: 'Activities',
    ignoreFilter: true,
    items: activities.value.map((a) => ({ id: `activity-${a.id}`, label: a.subject, suffix: a.kind, icon: 'list-checks', to: `/activities/${a.id}` })),
  },
])

async function find<T>(list: () => Promise<{ items: T[] }>): Promise<T[]> {
  if (!workspace.value || !canInWorkspace('read')) return []
  try {
    return (await list()).items
  } catch (e) {
    handleWorkspaceError(e)
    return []
  }
}

let wait: ReturnType<typeof setTimeout> | undefined
let asked = 0

function clear() {
  companies.value = []
  contacts.value = []
  deals.value = []
  activities.value = []
}

const offClear = onWorkspaceClear(() => {
  clearTimeout(wait)
  asked++
  term.value = ''
  clear()
  looking.value = false
})

watch(term, (typed) => {
  clearTimeout(wait)
  const q = typed.trim()
  if (q.length < 2 || !workspace.value) {
    asked++
    clear()
    looking.value = false
    return
  }
  const startEpoch = workspaceEpoch.value
  looking.value = true
  wait = setTimeout(async () => {
    const mine = ++asked
    const [co, ct, de, ac] = await Promise.all([
      find(() => api.companies.list({ q, per_page: 5 })),
      find(() => api.contacts.list({ q, per_page: 5 })),
      find(() => api.deals.list({ q, per_page: 5 })),
      find(() => api.activities.list({ q, per_page: 5 })),
    ])
    if (mine !== asked || startEpoch !== workspaceEpoch.value) return
    companies.value = co
    contacts.value = ct
    deals.value = de
    activities.value = ac
    looking.value = false
  }, 180)
})

watch(open, (is) => {
  if (!is) term.value = ''
})

function onKey(event: KeyboardEvent) {
  if (event.key.toLowerCase() === 'k' && (event.metaKey || event.ctrlKey)) {
    event.preventDefault()
    open.value = !open.value
  }
}

onMounted(() => document.addEventListener('keydown', onKey))
onScopeDispose(() => {
  clearTimeout(wait)
  offClear()
  if (typeof document !== 'undefined') document.removeEventListener('keydown', onKey)
})
</script>

<template>
  <Dialog v-model:open="open" :title="searchLabel">
    <Button class="launcher" variant="outline" tone="neutral" size="sm" icon="search">
      <span class="launcher__words">{{ searchLabel }}</span>
      <Kbd value="command" size="sm" /><Kbd value="K" size="sm" />
    </Button>
    <template #body>
      <CommandPalette
        v-model:search-term="term"
        :groups="groups"
        :loading="looking"
        placeholder="Find a company, contact, deal or activity, or jump to a page"
        @select="open = false"
      />
    </template>
  </Dialog>
</template>
