<script setup vapor lang="ts">
// The search in the frame's header. A press, or Cmd+K (Ctrl+K), opens a
// palette that goes to a page and, as you type, finds companies, contacts
// and deals: the server does each search (GET /api/<records>?q=), so it
// looks through every record, not only the ones on screen. A visitor is
// searched only in what they may read. Add a page to `pages` when you add
// one to web/pages.
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'
import { useSession, type CommandGroup, type CommandItem } from '@weft/ui'
import { api, type Company, type Contact, type Deal } from '../.weft-types/api.ts'

const open = ref(false)
const term = ref('')
const companies = ref<Company[]>([])
const contacts = ref<Contact[]>([])
const deals = ref<Deal[]>([])
const looking = ref(false)
const { can } = useSession()

const pages: CommandItem[] = [
  { id: 'dashboard', label: 'Dashboard', icon: 'layout-dashboard', to: '/' },
  { id: 'companies', label: 'Companies', icon: 'building-2', to: '/companies' },
  { id: 'contacts', label: 'Contacts', icon: 'contact', to: '/contacts' },
  { id: 'pipeline', label: 'Pipeline', icon: 'kanban', to: '/pipeline' },
  { id: 'deals', label: 'Deals', icon: 'handshake', to: '/deals' },
  { id: 'activities', label: 'Activities', icon: 'list-checks', to: '/activities' },
  { id: 'users', label: 'Users', icon: 'users', to: '/users' },
  { id: 'account', label: 'Account', icon: 'user', to: '/account' },
]
const money = (v: number) => v.toLocaleString(undefined, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })
const fullName = (c: Contact) => [c.first_name, c.last_name].filter(Boolean).join(' ')
// What the server found is listed as it came: it did the matching.
const groups = computed<CommandGroup[]>(() => [
  { id: 'go', label: 'Go to', items: pages },
  { id: 'companies', label: 'Companies', ignoreFilter: true, items: companies.value.map((c) => ({ id: `company-${c.id}`, label: c.name, suffix: c.industry, icon: 'building-2', to: `/companies/${c.id}` })) },
  { id: 'contacts', label: 'Contacts', ignoreFilter: true, items: contacts.value.map((c) => ({ id: `contact-${c.id}`, label: fullName(c), suffix: c.company?.name ?? c.email, icon: 'contact', to: `/contacts/${c.id}` })) },
  { id: 'deals', label: 'Deals', ignoreFilter: true, items: deals.value.map((d) => ({ id: `deal-${d.id}`, label: d.title, suffix: `${money(d.amount)}, ${d.stage}`, icon: 'handshake', to: `/deals/${d.id}` })) },
])

// A search of one resource the visitor may read: nothing when they may not,
// and nothing when it fails, so the others are still listed.
async function find<T>(perm: string, list: () => Promise<{ items: T[] }>): Promise<T[]> {
  if (!can(perm)) return []
  try {
    return (await list()).items
  } catch {
    return []
  }
}

// One search at a time, a moment after the typing stops; an answer to an
// older question, come late, is dropped.
let wait: ReturnType<typeof setTimeout> | undefined
let asked = 0
function clear() {
  companies.value = []
  contacts.value = []
  deals.value = []
}
watch(term, (typed) => {
  clearTimeout(wait)
  const q = typed.trim()
  if (q.length < 2) {
    asked++
    clear()
    looking.value = false
    return
  }
  looking.value = true
  wait = setTimeout(async () => {
    const mine = ++asked
    const [co, ct, de] = await Promise.all([
      find('companies:read', () => api.companies.list({ q, per_page: 5 })),
      find('contacts:read', () => api.contacts.list({ q, per_page: 5 })),
      find('deals:read', () => api.deals.list({ q, per_page: 5 })),
    ])
    if (mine !== asked) return
    companies.value = co
    contacts.value = ct
    deals.value = de
    looking.value = false
  }, 180)
})
// Shut, it forgets what was typed.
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
  if (typeof document !== 'undefined') document.removeEventListener('keydown', onKey)
})
</script>

<template>
  <Dialog v-model:open="open" title="Search">
    <Button class="launcher" variant="outline" tone="neutral" size="sm" icon="search">
      <span class="launcher__words">Search</span>
      <Kbd value="command" size="sm" /><Kbd value="K" size="sm" />
    </Button>
    <template #body>
      <CommandPalette v-model:search-term="term" :groups="groups" :loading="looking" placeholder="Go to a page, or find a company, contact or deal" @select="open = false" />
    </template>
  </Dialog>
</template>
