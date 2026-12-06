// Relation picker choices read from /all in the active workspace.
import { type Ref } from './.weft-types/api.ts'
import { canInWorkspace, handleWorkspaceError } from './workspace.ts'

export type Choice = { label: string; value: number }

export async function workspaceChoices(all: () => Promise<Ref[]>): Promise<Choice[]> {
  if (!canInWorkspace('read')) return []
  try {
    return (await all()).map((r) => ({ label: r.name, value: r.id }))
  } catch (e) {
    handleWorkspaceError(e)
    return []
  }
}

export async function choicesOf(can: (perm: string) => boolean, perm: string, all: () => Promise<Ref[]>): Promise<Choice[]> {
  if (!can(perm) && !canInWorkspace('read')) return []
  return workspaceChoices(all)
}
