<script setup vapor lang="ts">
// Always-visible workspace switcher in the frame header: lists the visitor's
// workspaces with their role in each, switches this tab cleanly, and offers
// workspace creation (app-wide owner/administrator) and renaming (workspace
// owner/administrator).
import { computed, ref } from 'vue'
import { useSession, type MenuItem } from '@weft/ui'
import { formProblem } from '../answers.ts'
import { useWorkspace } from '../workspace.ts'

const { session } = useSession()
const { workspaces, workspace, can, switchTo, create, rename } = useWorkspace()

const canCreateWorkspace = computed(() => {
  const appRole = session.user?.role
  return appRole === 'owner' || appRole === 'administrator'
})
const canRenameWorkspace = computed(() => can('renameWorkspace') && workspace.value !== null)

const createOpen = ref(false)
const createName = ref('')
const createProblem = ref('')
const creating = ref(false)

const renameOpen = ref(false)
const renameName = ref('')
const renameProblem = ref('')
const renaming = ref(false)

const roleLabel = (r: string) => (r ? r.charAt(0).toUpperCase() + r.slice(1) : '')

const menuItems = computed<MenuItem[][]>(() => {
  const groups: MenuItem[][] = []
  if (workspaces.value.length > 0) {
    groups.push([
      { type: 'label', label: 'Workspaces' },
      ...workspaces.value.map((w) => ({
        type: 'radio' as const,
        label: w.name,
        description: roleLabel(w.role),
        checked: w.id === workspace.value?.id,
        onUpdateChecked: () => {
          if (w.id !== workspace.value?.id) void switchTo(w.id)
        },
      })),
    ])
  }
  const actions: MenuItem[] = [{ label: 'Workspace members', icon: 'users', to: '/members' }]
  if (canRenameWorkspace.value) {
    actions.push({
      label: 'Rename workspace',
      icon: 'pencil',
      onSelect: () => {
        renameName.value = workspace.value?.name ?? ''
        renameProblem.value = ''
        renameOpen.value = true
      },
    })
  }
  if (canCreateWorkspace.value) {
    actions.push({
      label: 'New workspace',
      icon: 'plus',
      onSelect: () => {
        createName.value = ''
        createProblem.value = ''
        createOpen.value = true
      },
    })
  }
  groups.push(actions)
  return groups
})

async function submitCreate() {
  const trimmed = createName.value.trim()
  if (!trimmed) {
    createProblem.value = 'Enter a workspace name.'
    return
  }
  creating.value = true
  createProblem.value = ''
  try {
    await create(trimmed)
    createOpen.value = false
  } catch (e) {
    createProblem.value = formProblem(e).message
  } finally {
    creating.value = false
  }
}

async function submitRename() {
  if (!workspace.value) return
  const trimmed = renameName.value.trim()
  if (!trimmed) {
    renameProblem.value = 'Enter a workspace name.'
    return
  }
  renaming.value = true
  renameProblem.value = ''
  try {
    await rename(workspace.value.id, trimmed)
    renameOpen.value = false
  } catch (e) {
    renameProblem.value = formProblem(e).message
  } finally {
    renaming.value = false
  }
}
</script>

<template>
  <DropdownMenu v-if="session.user" :items="menuItems" placement="bottom-start">
    <Button
      variant="outline"
      tone="neutral"
      size="sm"
      icon="building-2"
      trailing-icon="chevron-down"
      :label="workspace ? workspace.name : 'Workspaces'"
      aria-label="Switch workspace"
    />
  </DropdownMenu>

  <Dialog v-model:open="createOpen" title="New workspace" description="Create a separate workspace for a customer company.">
    <template #body>
      <Stack :gap="4">
        <Alert v-if="createProblem" tone="danger" :title="createProblem" />
        <FormField label="Workspace name" required>
          <Input v-model="createName" placeholder="Juniper Sales" />
        </FormField>
      </Stack>
    </template>
    <template #footer="{ close }">
      <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
      <Button label="Create workspace" :loading="creating" @click="submitCreate" />
    </template>
  </Dialog>

  <Dialog v-model:open="renameOpen" title="Rename workspace" description="Update the name shown across this workspace.">
    <template #body>
      <Stack :gap="4">
        <Alert v-if="renameProblem" tone="danger" :title="renameProblem" />
        <FormField label="Workspace name" required>
          <Input v-model="renameName" />
        </FormField>
      </Stack>
    </template>
    <template #footer="{ close }">
      <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
      <Button label="Save name" :loading="renaming" @click="submitRename" />
    </template>
  </Dialog>
</template>
