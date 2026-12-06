<script setup vapor lang="ts">
// Header account popover (crm-ui v13): signed-in user's name, email and
// workspace role, links to Profile (/account), Settings (/settings), Workspace
// members (/members), Sign out, and the Light / Dark appearance RadioGroup.
import { computed, ref } from 'vue'
import { useSession } from '@weft/ui'
import { useAppearance, type ColorScheme } from '../theme.ts'
import { workspace } from '../workspace.ts'

const { session, signOut } = useSession()
const { scheme, setScheme } = useAppearance()
const open = ref(false)
const problem = ref('')

const schemeChoices = [
  { label: 'Light', value: 'light' },
  { label: 'Dark', value: 'dark' },
]

async function leave() {
  problem.value = await signOut()
}

function onSchemeChange(val: string | number | null) {
  if (val === 'light' || val === 'dark') setScheme(val as ColorScheme)
}

const displayName = computed(() => session.user?.name || session.user?.email || 'Account')
const roleLabel = computed(() => {
  const r = workspace.value?.role
  return r ? r.charAt(0).toUpperCase() + r.slice(1) : ''
})

const signIn = computed(() => {
  if (typeof location === 'undefined' || ['/login', '/setup', '/register', '/forgot', '/password', '/invitation'].includes(location.pathname)) return ''
  return `/login?next=${encodeURIComponent(location.pathname + location.search)}`
})
</script>

<template>
  <Stack direction="row" :gap="2" align="center">
    <template v-if="session.user">
      <span v-if="problem" role="alert">{{ problem }}</span>
      <Popover v-model:open="open" title="Account" placement="bottom-end">
        <Button class="dash-who" variant="ghost" tone="neutral" size="sm" :aria-label="`${displayName} account`">
          <Avatar :name="displayName" size="sm" />
          <span class="dash-who__address">{{ displayName }}</span>
        </Button>
        <template #content="{ close }">
          <div class="crm-popover-panel">
            <Stack :gap="3">
              <Stack :gap="1">
                <strong>{{ displayName }}</strong>
                <span class="crm-eyebrow">{{ session.user.email }}</span>
                <Stack v-if="workspace" direction="row" :gap="2" align="center">
                  <Badge :label="`${workspace.name} · ${roleLabel}`" variant="soft" />
                </Stack>
              </Stack>
              <Divider />
              <Stack :gap="2">
                <Link to="/account" @click="close()">Profile</Link>
                <Link to="/settings" @click="close()">Settings</Link>
                <Link to="/members" @click="close()">Workspace members</Link>
              </Stack>
              <Divider />
              <RadioGroup
                :model-value="scheme"
                legend="Appearance"
                orientation="horizontal"
                :items="schemeChoices"
                @update:model-value="onSchemeChange"
              />
              <Divider />
              <Button label="Sign out" icon="log-out" variant="soft" tone="neutral" size="sm" @click="leave" />
            </Stack>
          </div>
        </template>
      </Popover>
    </template>
    <Link v-else-if="!session.loading && !session.problem && signIn" :to="signIn">Sign in</Link>
  </Stack>
</template>
