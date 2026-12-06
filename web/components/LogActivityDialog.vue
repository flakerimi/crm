<script setup vapor lang="ts">
// Quick activity logger matching crm-ui v13 (#activity): logs a call, note,
// email or meeting, sets an optional follow-up date, and optionally advances
// the linked deal's stage in the same step.
import { computed, reactive, ref, watch } from 'vue'
import { dateToWire } from '@weft/ui'
import { api, type Activity, type Contact, type Deal } from '../.weft-types/api.ts'
import { formProblem } from '../answers.ts'
import { canInWorkspace, handleWorkspaceError, workspaceEpoch } from '../workspace.ts'

const props = withDefaults(
  defineProps<{
    open?: boolean
    deal?: Deal | null
    contact?: Contact | null
    defaultDealId?: number | null
    defaultContactId?: number | null
    companyName?: string
    triggerLabel?: string
    triggerIcon?: string
    triggerVariant?: 'solid' | 'outline' | 'soft' | 'ghost'
    hideTrigger?: boolean
  }>(),
  {
    open: undefined,
    deal: null,
    contact: null,
    defaultDealId: null,
    defaultContactId: null,
    companyName: '',
    triggerLabel: 'Log activity',
    triggerIcon: 'plus',
    triggerVariant: 'solid',
    hideTrigger: false,
  },
)

const emit = defineEmits<{
  'update:open': [open: boolean]
  saved: [activity: Activity]
}>()

const localOpen = ref(false)
const dialogOpen = computed({
  get: () => (props.open !== undefined ? props.open : localOpen.value),
  set: (v: boolean) => {
    localOpen.value = v
    emit('update:open', v)
  },
})

const canCreate = computed(() => canInWorkspace('create'))

const kinds = [
  { label: 'Call', value: 'call' },
  { label: 'Note', value: 'note' },
  { label: 'Meeting', value: 'meeting' },
  { label: 'Email', value: 'email' },
]
const stages: { label: string; value: Deal['stage'] }[] = [
  { label: 'Lead', value: 'lead' },
  { label: 'Qualified', value: 'qualified' },
  { label: 'Proposal', value: 'proposal' },
  { label: 'Won', value: 'won' },
  { label: 'Lost', value: 'lost' },
]

const contactOptions = ref<{ label: string; value: number }[]>([])
const dealOptions = ref<{ label: string; value: number }[]>([])
const saving = ref(false)
const problem = ref('')

const draft = reactive<{
  kind: Activity['kind']
  subject: string
  body: string
  followUpDate: string | null
  done: boolean
  contact_id: number | null
  deal_id: number | null
  stage: Deal['stage'] | ''
}>({
  kind: 'call',
  subject: '',
  body: '',
  followUpDate: null,
  done: false,
  contact_id: null,
  deal_id: null,
  stage: '',
})

const contextLine = computed(() => {
  const parts = [
    props.contact ? [props.contact.first_name, props.contact.last_name].filter(Boolean).join(' ') : props.deal?.contact?.name,
    props.companyName || props.deal?.company?.name || props.contact?.company?.name,
    props.deal?.title,
  ].filter(Boolean)
  return parts.join(' · ')
})

async function loadChoices() {
  const epoch = workspaceEpoch.value
  try {
    const [cts, dls] = await Promise.all([api.contacts.all(), api.deals.all()])
    if (epoch !== workspaceEpoch.value) return
    contactOptions.value = cts.map((c) => ({ label: c.name, value: c.id }))
    dealOptions.value = dls.map((d) => ({ label: d.name, value: d.id }))
  } catch (e) {
    handleWorkspaceError(e)
  }
}

function resetDraft() {
  problem.value = ''
  draft.kind = 'call'
  draft.subject = props.deal ? `Follow up on ${props.deal.title}` : props.contact ? `Call ${props.contact.first_name}` : ''
  draft.body = ''
  draft.followUpDate = null
  draft.done = false
  draft.contact_id = props.contact?.id ?? props.deal?.contact_id ?? props.defaultContactId ?? null
  draft.deal_id = props.deal?.id ?? props.defaultDealId ?? null
  draft.stage = props.deal?.stage ?? ''
}

watch(dialogOpen, (isOpen) => {
  if (isOpen) {
    resetDraft()
    void loadChoices()
  }
})

async function save() {
  const subj = draft.subject.trim()
  if (!subj) {
    problem.value = 'Enter a subject for the activity.'
    return
  }
  saving.value = true
  problem.value = ''
  try {
    const dueWire = draft.followUpDate ? dateToWire(draft.followUpDate) : null
    const created = await api.activities.create({
      kind: draft.kind,
      subject: subj,
      body: draft.body.trim(),
      due_at: dueWire,
      done: draft.done,
      contact_id: draft.contact_id,
      deal_id: draft.deal_id,
    })
    if (draft.deal_id && draft.stage && (!props.deal || draft.stage !== props.deal.stage)) {
      await api.deals.update(draft.deal_id, { stage: draft.stage })
    }
    dialogOpen.value = false
    emit('saved', created)
  } catch (e) {
    if (!handleWorkspaceError(e)) problem.value = formProblem(e).message
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <template v-if="canCreate">
    <Button
      v-if="!hideTrigger"
      :label="triggerLabel"
      :icon="triggerIcon"
      :variant="triggerVariant"
      @click="dialogOpen = true"
    />
    <Dialog v-model:open="dialogOpen" title="Log activity" :description="contextLine || 'Record a call, note, email or meeting in this workspace.'">
      <template #body>
        <Stack :gap="4">
          <Alert v-if="problem" tone="danger" :title="problem" />
          <FormField label="Type">
            <Select v-model="draft.kind" :items="kinds" />
          </FormField>
          <FormField label="Subject" required>
            <Input v-model="draft.subject" placeholder="Call Elena about the renewal" />
          </FormField>
          <FormField label="Notes">
            <Textarea v-model="draft.body" placeholder="What did you discuss?" />
          </FormField>
          <FormField label="Follow-up date">
            <DatePicker v-model="draft.followUpDate" />
          </FormField>
          <FormField v-if="!contact" label="Contact">
            <Select v-model="draft.contact_id" :items="contactOptions" placeholder="Optional contact" />
          </FormField>
          <FormField v-if="!deal" label="Deal">
            <Select v-model="draft.deal_id" :items="dealOptions" placeholder="Optional deal" />
          </FormField>
          <FormField v-if="draft.deal_id" label="Deal stage">
            <Select v-model="draft.stage" :items="stages" placeholder="Keep current stage" />
          </FormField>
          <Checkbox v-model="draft.done" label="Mark activity done" />
        </Stack>
      </template>
      <template #footer="{ close }">
        <Button label="Cancel" variant="ghost" tone="neutral" @click="close()" />
        <Button label="Save activity" :loading="saving" @click="save" />
      </template>
    </Dialog>
  </template>
</template>
