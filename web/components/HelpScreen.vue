<script setup vapor lang="ts">
// Help screen (/help, crm-ui v13): workspace navigation and shortcuts guide.
import AppFrame from './AppFrame.vue'
</script>

<template>
  <AppFrame current="/help" unscoped>
    <Page title="Help">
      <template #header>
        <Stack :gap="1">
          <Link to="/" class="crm-back">‹ Overview</Link>
          <h1 class="weft-page__title">Help</h1>
          <p class="crm-eyebrow">Working with workspaces, pipeline stages and integrations in Juniper CRM</p>
        </Stack>
      </template>

      <Stack :gap="6">
        <Section title="Quick guides">
          <div class="crm-record-grid">
            <div class="crm-record-card">
              <Link to="/pipeline" class="dash-name">Sales pipeline</Link>
              <span class="dash-meta">Move deals from Lead through Qualified, Proposal, Won or Lost</span>
            </div>
            <div class="crm-record-card">
              <Link to="/members" class="dash-name">Workspace members &amp; invitations</Link>
              <span class="dash-meta">Viewer, Member, Administrator and Owner roles per workspace</span>
            </div>
            <div class="crm-record-card">
              <Link to="/integrations" class="dash-name">Integration settings</Link>
              <span class="dash-meta">API credentials and outbound webhook deliveries</span>
            </div>
            <div class="crm-record-card">
              <Link to="/account" class="dash-name">Account &amp; security</Link>
              <span class="dash-meta">Profile name, password, active browser sessions and keys</span>
            </div>
          </div>
        </Section>

        <Section title="Keyboard shortcuts">
          <Card>
            <Stack direction="row" :gap="3" align="center" wrap>
              <Kbd value="Mod+K" />
              <span>Search companies, contacts, deals and activities in the active workspace, or jump to any screen.</span>
            </Stack>
          </Card>
        </Section>
      </Stack>
    </Page>
  </AppFrame>
</template>
