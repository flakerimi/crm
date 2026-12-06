// The logic of the Integrations screen (docs/ui.md, Integrations): the
// choices a credential or webhook offers, the address check made before a
// webhook is sent, who manages integrations, and how states read. Kept free
// of the generated client so tests import it directly.

export type Choice = {
  value: string
  label: string
}

export type Tone = 'success' | 'warning' | 'danger' | 'neutral'

const resources = ['companies', 'contacts', 'deals', 'activities'] as const
const credentialVerbs = ['read', 'create', 'update', 'delete'] as const
const webhookActions = ['created', 'updated', 'deleted'] as const

const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** The 16 `<resource>:<action>` a credential may be given (docs/api-v1.md). */
export function credentialActionItems(): Choice[] {
  return resources.flatMap((r) => credentialVerbs.map((v) => ({ value: `${r}:${v}`, label: `${title(r)} · ${v}` })))
}

/** The resources a webhook may choose (docs/webhooks.md). */
export function webhookResourceItems(): Choice[] {
  return resources.map((r) => ({ value: r, label: title(r) }))
}

/** The actions a webhook may choose. */
export function webhookActionItems(): Choice[] {
  return webhookActions.map((a) => ({ value: a, label: title(a) }))
}

/**
 * What is wrong with a webhook address, or '' when nothing is: the server's
 * own rule (https, a host, no user or password), checked before sending.
 */
export function webhookURLProblem(raw: string): string {
  const fix = 'Give an https:// address with a host, and no user or password in it.'
  let u: URL
  try {
    u = new URL(raw.trim())
  } catch {
    return fix
  }
  if (u.protocol !== 'https:' || !u.hostname || u.username || u.password || raw.length > 2000) return fix
  return ''
}

/** Whether a workspace role manages credentials, webhooks and the audit. */
export function canManageIntegrations(role: string | null | undefined): boolean {
  return role === 'owner' || role === 'administrator'
}

/** Whether a delivery may be replayed: any that is not waiting already. */
export function canReplay(d: { state: string }): boolean {
  return d.state !== 'pending'
}

/** The tone of a delivery's state. */
export function deliveryTone(state: string): Tone {
  switch (state) {
    case 'delivered':
      return 'success'
    case 'pending':
      return 'warning'
    case 'failed':
      return 'danger'
  }
  return 'neutral'
}

/** The tone of a token's or credential's state. */
export function stateTone(state: string): Tone {
  switch (state) {
    case 'active':
      return 'success'
    case 'expired':
      return 'warning'
  }
  return 'neutral'
}

/** The deliveries filter for a state choice: none for `all`. */
export function deliveryFilter(state: string): Record<string, string> | undefined {
  return state === 'all' ? undefined : { state }
}

/** The state choices of the deliveries filter. */
export const deliveryStates: Choice[] = ['all', 'pending', 'delivered', 'failed', 'cancelled'].map((s) => ({ value: s, label: title(s) }))
