// The choices a form offers for a relation, read from another resource's
// /all. The visitor may read the records of one resource and not another's
// (a role with contacts:read and no companies:read), so a lookup is asked
// only with its own permission, and one that fails leaves its choices empty
// rather than the list or the dashboard that asked for it: the table still
// lists, and the relation's column still shows each row's name.
import { sessionEnded } from '@weft/ui'
import { ApiError, type Ref } from './.weft-types/api.ts'

export type Choice = { label: string; value: number }

export async function choicesOf(can: (perm: string) => boolean, perm: string, all: () => Promise<Ref[]>): Promise<Choice[]> {
  if (!can(perm)) return []
  try {
    return (await all()).map((r) => ({ label: r.name, value: r.id }))
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) void sessionEnded()
    return []
  }
}
