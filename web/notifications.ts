// Classifies open follow-up activities for the Overview agenda and the
// Notifications menu/page, linking every item to its workspace (docs/ui.md).

export interface ActivitySummaryInput {
  id: number
  kind: string
  subject: string
  due_at?: string | null
  done: boolean
  contact?: { id: number; name: string } | null
  deal?: { id: number; name: string } | null
}

export interface AgendaItem {
  id: number
  subject: string
  kind: string
  timeLabel: string
  contextLabel: string
  overdue: boolean
  dueToday: boolean
  href: string
}

export interface NotificationItem {
  id: string
  title: string
  subtitle: string
  overdue: boolean
  href: string
}

function utcDayKey(d: Date): string {
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}-${String(d.getUTCDate()).padStart(2, '0')}`
}

function formatClock(d: Date): string {
  return `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`
}

function formatShortDate(d: Date): string {
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' })
}

export function workspaceHref(pathname: string, workspaceId: number | null | undefined): string {
  if (!workspaceId) return pathname
  const sep = pathname.includes('?') ? '&' : '?'
  return `${pathname}${sep}workspace=${encodeURIComponent(String(workspaceId))}`
}

export function classifyAgendaAndNotifications(
  activities: ActivitySummaryInput[],
  workspaceId: number | null | undefined,
  workspaceName: string,
  now: Date = new Date(),
): { dueCount: number; agenda: AgendaItem[]; notifications: NotificationItem[] } {
  const todayKey = utcDayKey(now)
  const open = activities.filter((a) => !a.done)

  const withParsed = open.map((a) => {
    const due = a.due_at ? new Date(a.due_at) : null
    const validDue = due && !Number.isNaN(due.getTime()) ? due : null
    const dayKey = validDue ? utcDayKey(validDue) : null
    const overdue = dayKey !== null && dayKey < todayKey
    const dueToday = dayKey === todayKey
    return { raw: a, due: validDue, overdue, dueToday }
  })

  withParsed.sort((x, y) => {
    if (x.due && y.due) return x.due.getTime() - y.due.getTime()
    if (x.due) return -1
    if (y.due) return 1
    return x.raw.id - y.raw.id
  })

  const agenda: AgendaItem[] = []
  const notifications: NotificationItem[] = []
  let dueCount = 0

  for (const entry of withParsed) {
    const { raw, due, overdue, dueToday } = entry
    const href = workspaceHref(`/activities/${raw.id}`, workspaceId)
    const contextParts = [raw.contact?.name, raw.deal?.name].filter(Boolean)
    const contextLabel = contextParts.length > 0 ? contextParts.join(' · ') : raw.kind
    const timeLabel = due ? (dueToday ? formatClock(due) : overdue ? `Overdue · ${formatShortDate(due)}` : formatShortDate(due)) : 'Open'

    if (overdue || dueToday || agenda.length < 5) {
      agenda.push({
        id: raw.id,
        subject: raw.subject,
        kind: raw.kind,
        timeLabel,
        contextLabel,
        overdue,
        dueToday,
        href,
      })
    }

    if (overdue || dueToday) {
      dueCount++
      const whenWord = overdue ? `Overdue (${due ? formatShortDate(due) : 'open'})` : `Due today · ${due ? formatClock(due) : ''}`.replace(/ · $/, '')
      notifications.push({
        id: `act-${raw.id}`,
        title: raw.subject,
        subtitle: [workspaceName, whenWord, raw.contact?.name ?? raw.deal?.name].filter(Boolean).join(' · '),
        overdue,
        href,
      })
    }
  }

  return { dueCount, agenda: agenda.slice(0, 8), notifications }
}
