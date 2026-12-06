# Workspace UI (`crm-ui v13`)

This is the contract of row `crm-ui-v13` (plan `crm-workspaces`), implementing the agreed `crm-ui v13` design (`#200`, *Juniper Sales · regular-weight board heading*) over the approved PRD (`docs/PRD.md`, q153) and workspace foundation contract (`docs/workspaces.md`).

## Look and appearance

- **Juniper CRM palette.** `web/styles/app.css` sets `--weft-*` theme tokens for light (`:root, [data-weft-scheme="light"]`) and dark (`[data-weft-scheme="dark"]` and `prefers-color-scheme: dark` when not forced light): warm paper and wash surfaces, warm ink, subtle borders, and berry-crimson primary accents (`#ba264e` light, `#ff91ab` dark). Every custom style rule uses `--weft-*` tokens with fallbacks.
- **Appearance switcher.** Signed-in and access pages read `crm:scheme` (`light` or `dark`) from `localStorage` before paint (`usePrePaint`) and set `data-weft-scheme` on `<html>`; the account menu (`SessionBar.vue`) and `/settings` let the visitor switch between `Light` and `Dark` immediately.
- **No horizontal page scroll on phones.** `.weft-app-shell__header` wraps its search/workspace bar onto a second full-width row below `640px`, tables and stage boards scroll inside `min-inline-size: 0` containers (`overflow-x: auto`), and long text wraps, so `document.documentElement.scrollWidth <= window.innerWidth` holds at `360px` width across the workflow.

## Frame, navigation and header tools

Every signed-in page renders one screen island (`web/components/<Name>Screen.vue`) around `AppFrame.vue`:

- **Sidebar and mobile navigation (`AppShell`):** `Overview` (`/`), `Pipeline` (`/pipeline`), `Deals` (`/deals`), `Companies` (`/companies`), `Contacts` (`/contacts`), `Activities` (`/activities`), `Members` (`/members`) and `Integrations` (`/integrations`). `/account`, `/users`, `/settings`, `/notifications` and `/help` render inside the same frame.
- **Brand and workspace switcher (`WorkspaceSwitcher.vue`):** `juniper` wordmark plus an always-visible workspace switcher showing the active workspace name and role. Members switch between their workspaces; app-wide `owner` and `administrator` accounts can create a workspace; workspace `owner` and `administrator` members can rename the active workspace.
- **Search (`Launcher.vue`):** `Cmd+K` / `Ctrl+K` or header pill (`Search <Workspace>`) searches companies, contacts, deals and activities in the active workspace and jumps to any screen.
- **Notifications (`NotificationsMenu.vue` and `/notifications`):** header popover (bottom sheet on touch) with unread/due `Chip` listing overdue and due-today open activities in the active workspace (linking to `/activities/<id>?workspace=<wid>`) plus live workspace activity during the session.
- **Help (`/help`), Invitations (`/invitation`) and Account (`SessionBar.vue`, `/account`, `/settings`):** avatar popover showing the signed-in user's name, email and workspace role, links to `Profile` (`/account`), `Settings` (`/settings`), `Workspace members` (`/members`), `Sign out`, and the `Light` / `Dark` appearance `RadioGroup`. Access pages (`/login`, `/setup`, `/register`, `/forgot`, `/password`, `/invitation`) and `/404` carry the Juniper CRM surface and typography without the signed-in frame. `/invitation` reads `#token=<token>` from the fragment (preserving it in `sessionStorage` across `/login?next=/invitation` without exposing it in query parameters), inspects `POST /api/workspaces/invitation`, offers `accept` for the matching signed-in email, `sign in` / `switch account` for existing accounts, or `join` + `/api/auth/login` for new accounts (falling back to ordinary sign-in without re-submitting the consumed token if post-join login fails).

## Tab workspace state, role gating and live stream

`web/workspace.ts` owns the tab's active workspace, role checks and live stream:

1. **Tab selection order.** On load, the tab picks `?workspace=<id>` from the URL query when the signed-in user belongs to that workspace; else `sessionStorage` (`crm:workspace`); else the `current` entry from `GET /api/workspaces` (falling back to the first membership).
2. **Explicit request scope before mount.** `AppFrame` resolves the tab's workspace and calls `setBase('/w/' + workspace.id)` before mounting its default slot, so no resource list, detail, lookup or stats request fires without `/w/<id>`. While loading, a `Skeleton` is shown; an account with zero workspace memberships sees a clean `EmptyState` (with `New workspace` if permitted, and unprefixed `/api/auth/*` account/sign-out access).
3. **Clean workspace switch.** Switching workspace increments a monotonic workspace epoch, closes the previous `EventSource`, clears `Launcher` search results and notification state, updates `sessionStorage`, calls `setBase('/w/' + next.id)` and `POST /api/workspaces/{id}/select`, opens `EventSource('/api/workspaces/live?workspace=' + next.id)`, and keys `AppFrame`'s content slot on `workspace.id` so child views remount cleanly and late responses from the previous epoch are ignored. Switching while on a record detail path (`/<resource>/<id>`) navigates to `/<resource>`.
4. **Membership revocation recovery.** A `403` on a workspace-scoped call or a closed live stream resets `setBase('')` and reloads `GET /api/workspaces`, moving the tab to a remaining membership or the no-workspace state.
5. **Tab-role authorization.** UI controls check `canInWorkspace(action)` from the tab's `WorkspaceView.role` rather than app-wide `useSession().can`:
   - `viewer`: read records and members;
   - `member`: read, create and edit companies, contacts, deals and activities;
   - `administrator`: also delete records, rename the workspace, and add/edit/remove `viewer` and `member` memberships;
   - `owner`: also appoint, demote or remove `administrator` and `owner` memberships (never changing or removing self, and never removing the last owner).
6. **Live updates (`useWorkspaceLive`).** Replaces `useLive` and `DataTable`'s `live` prop, subscribing to `GET /api/workspaces/live?workspace=<id>` (`event: ready` and `event: change` with `{workspace_id, resource, action, id}`) and refreshing active views on matching resource changes and on every reconnect `ready` (since the stream does not replay).

## Screens and linked sales workflow

- **Sales overview (`/` — `DashboardScreen.vue`, `PipelineOverview.vue`):** displays `<Workspace> · <Date>`, `Sales overview` heading, `Log activity` button, three metric `StatCard`s (`Open pipeline` linking to `/pipeline`, `Won this month` linking to `/deals`, `Open activities` linking to `/activities`), `Recent deals by stage` with a regular-weight (`400`) section heading and 5-stage horizontal-scroll kanban (`Lead`, `Qualified`, `Proposal`, `Won`, `Lost`) linking each card to `/deals/<id>`, and `Due today` follow-up agenda linking each item to `/activities/<id>?workspace=<wid>`.
- **Pipeline board (`/pipeline` — `PipelineScreen.vue`, `PipelineBoard.vue`):** `‹ Overview` back link, regular-weight `Recent deals by stage` heading, 5-stage kanban with per-stage count and sum, links to `/deals/<id>` and `/companies/<id>`, stage `Select` for `member`+ (`Badge` for `viewer`), and quick `Log activity`.
- **Linked resource lists and detail views:**
  - `/companies` & `/companies/[id]`: company details, edit/delete by workspace role, related deals (`/deals/<id>`), company contacts (`/contacts/<id>`), and quick `Add contact` / `Add deal`.
  - `/contacts` & `/contacts/[id]`: contact details with clickable company link (`/companies/<id>`), related deals, recent activities, and `Log a call` (`LogActivityDialog.vue`).
  - `/deals` & `/deals/[id]`: three-card facts (`Deal value`, interactive `Stage` selector or badge, clickable `Company` and `Contact`; unknown historical `won_at` stays unshown/unknown), deal activities list, and `Log activity` dialog (call/note/email/meeting notes, `DatePicker` follow-up date, and optional stage transition in one submission).
  - `/activities` & `/activities/[id]`: clickable contact and deal links, `Mark done` / `Reopen`, and `Record outcome` follow-up logging.
- **Workspace members (`/members`) and settings (`/settings`):** list workspace members and roles, invite addresses by 7-day email link (`POST /api/workspaces/{id}/invitations`) or revoke pending invitations (`DELETE .../invitations/{invitation_id}`), add existing accounts or adjust/remove memberships within the caller's workspace role ceiling, transfer workspace ownership atomically (`POST /api/workspaces/{id}/transfer`, owner only), rename workspace, and toggle appearance.
- **Integrations (`/integrations`):** renders `API credentials` and `Webhook deliveries` sections honestly without fake records or no-op buttons; shows personal API keys when `API_KEYS=on` and clear empty states until `crm-api-v1` and `crm-webhooks` add workspace-scoped integration and webhook routes.
