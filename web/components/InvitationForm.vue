<script setup vapor lang="ts">
// Workspace invitation island (/invitation#token=...): reads the token from the
// URL fragment (or sessionStorage after a sign-in round-trip), inspects the
// invitation via POST /api/workspaces/invitation, and offers:
// - accept for the matching signed-in account,
// - sign in (preserving the token in sessionStorage across /login?next=/invitation),
// - switch account when signed in as another email, or
// - create account + join + sign in for an address with no account yet (falling
//   back to ordinary sign-in without re-consuming the token if login fails).
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useSession } from '@weft/ui'
import { api, ApiError, setBase } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import {
  acceptWorkspaceInvitation,
  clearInvitationToken,
  completeInvitationJoin,
  invitationStep,
  joinWorkspaceInvitation,
  lookupWorkspaceInvitation,
  readInvitationToken,
  type JoinFlowOutcome,
  type WorkspaceInvitationView,
} from '../workspace.ts'

const { session, refresh } = useSession()

const token = ref('')
const noToken = ref(false)
const loading = ref(true)
const busy = ref(false)
const info = ref<WorkspaceInvitationView | null>(null)
const problem = ref('')
const fieldErrors = ref<Record<string, string>>({})
const loginRecovery = ref<Extract<JoinFlowOutcome, { status: 'login_required' }> | null>(null)

const draft = reactive({
  name: '',
  password: '',
})

const step = computed(() => {
  if (!info.value) return null
  return invitationStep(info.value, session.user?.email ?? null)
})

const signInHref = '/login?next=%2Finvitation'

async function loadInvitation() {
  const storage = typeof window !== 'undefined' ? window.sessionStorage : null
  const found = readInvitationToken(typeof location !== 'undefined' ? location.hash : '', storage)
  if (typeof location !== 'undefined' && location.hash) {
    history.replaceState(history.state, '', location.pathname + location.search)
  }
  if (!found && token.value) return
  token.value = found
  noToken.value = found === ''
  info.value = null
  problem.value = ''
  fieldErrors.value = {}
  if (noToken.value) {
    loading.value = false
    return
  }
  loading.value = true
  try {
    await useSession().ready
    info.value = await lookupWorkspaceInvitation(found)
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) {
      clearInvitationToken(storage)
    }
    problem.value = formProblem(e).message
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadInvitation()
  window.addEventListener('hashchange', loadInvitation)
})

onUnmounted(() => {
  window.removeEventListener('hashchange', loadInvitation)
})

async function acceptNow() {
  if (!token.value) return
  busy.value = true
  problem.value = ''
  try {
    const joined = await acceptWorkspaceInvitation(token.value)
    clearInvitationToken(window.sessionStorage)
    location.assign(`/?workspace=${encodeURIComponent(String(joined.id))}`)
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) {
      clearInvitationToken(window.sessionStorage)
    }
    problem.value = formProblem(e).message
  } finally {
    busy.value = false
  }
}

async function switchAccountAndSignIn() {
  busy.value = true
  problem.value = ''
  try {
    setBase('')
    await api.auth.logout()
    await refresh()
    location.assign(signInHref)
  } catch (e) {
    problem.value = formProblem(e).message
  } finally {
    busy.value = false
  }
}

async function submitJoin() {
  if (!info.value || !token.value) return
  fieldErrors.value = {}
  problem.value = ''
  if (draft.password.length < 8) {
    fieldErrors.value = { password: 'Use at least 8 characters.' }
    return
  }
  busy.value = true
  try {
    const outcome = await completeInvitationJoin(
      {
        join: ({ token: t, password, name }) => joinWorkspaceInvitation(t, password, name),
        login: (creds) => {
          setBase('')
          return api.auth.login(creds)
        },
        logout: () => {
          setBase('')
          return api.auth.logout()
        },
        storage: window.sessionStorage,
      },
      {
        token: token.value,
        email: info.value.email,
        password: draft.password,
        name: draft.name,
        hadSession: Boolean(session.user),
      },
    )
    if (outcome.status === 'signed_in') {
      await refresh()
      location.assign(outcome.nextUrl)
      return
    }
    loginRecovery.value = outcome
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) {
      clearInvitationToken(window.sessionStorage)
    }
    const parsed = formProblem(e)
    fieldErrors.value = parsed.fields
    problem.value = parsed.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Stack v-if="loginRecovery" :gap="4">
    <Alert
      tone="warning"
      :title="`Joined ${loginRecovery.workspace.name}`"
      :description="loginRecovery.message"
    />
    <Button :to="loginRecovery.loginUrl" :label="`Sign in to ${loginRecovery.workspace.name}`" />
  </Stack>

  <Alert
    v-else-if="noToken"
    tone="warning"
    title="This page needs the link from your email."
    description="Open the workspace invitation link from your email, which ends in #token=…."
  >
    <template #actions>
      <Link to="/login">Go to sign in</Link>
    </template>
  </Alert>

  <Spinner v-else-if="loading" label="Checking invitation" />

  <Alert v-else-if="!info && problem" tone="danger" :title="problem">
    <template #actions>
      <Link to="/login">Go to sign in</Link>
    </template>
  </Alert>

  <Stack v-else-if="info" :gap="4">
    <Alert
      tone="primary"
      :title="`Join ${info.workspace} as ${info.role}`"
      :description="`Invited email: ${info.email}`"
    />
    <Alert v-if="problem" tone="danger" :title="problem" />

    <template v-if="step === 'accept'">
      <p class="crm-eyebrow">You are signed in as {{ session.user?.email }}.</p>
      <Button :label="`Join ${info.workspace}`" :loading="busy" @click="acceptNow" />
    </template>

    <template v-else-if="step === 'sign_in'">
      <p class="crm-eyebrow">
        {{ info.email }} already has an account. Sign in first, and we will bring you right back here to join {{ info.workspace }}.
      </p>
      <Button :to="signInHref" label="Sign in to accept" />
    </template>

    <template v-else-if="step === 'switch_account'">
      <Alert
        tone="warning"
        :title="`Signed in as ${session.user?.email}`"
        :description="`This invitation belongs to ${info.email}. Sign out and sign in as ${info.email} to accept it.`"
      />
      <Button :label="`Sign in as ${info.email}`" :loading="busy" @click="switchAccountAndSignIn" />
    </template>

    <form v-else-if="step === 'join'" @submit.prevent="submitJoin">
      <Stack :gap="4">
        <p v-if="session.user" class="crm-eyebrow">
          Creating this account will sign out {{ session.user.email }} and sign in as {{ info.email }}.
        </p>
        <FormField label="Your name" :error="fieldErrors.name">
          <Input v-model="draft.name" autocomplete="name" placeholder="Elena Rossi" />
        </FormField>
        <FormField label="Choose a password" description="At least 8 characters." required :error="fieldErrors.password">
          <Input v-model="draft.password" type="password" autocomplete="new-password" />
        </FormField>
        <Button type="submit" :label="`Join ${info.workspace}`" :loading="busy" />
        <Link :to="signInHref">Already have an account? Sign in</Link>
      </Stack>
    </form>
  </Stack>
</template>
