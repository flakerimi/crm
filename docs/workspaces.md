# Workspaces

This is the contract of row `crm-foundation` (plan `crm-workspaces`), from the approved PRD (`docs/PRD.md`, q153).
The UI row `crm-ui-v13` and the API row `crm-api-v1` build on it.
What is marked **default** is a choice made here that review may change.

## What a workspace is

A workspace belongs to one customer company: its people, and its companies, contacts, deals and activities.
A record of the four resources belongs to exactly one workspace, set when it is made and never changed.
A company record inside a workspace is a customer or prospect of that workspace's company, not the workspace itself.

## Who may do what

A person has one account (Warp's `auth`) and, per workspace, at most one membership with a role:

| Role | Records of the four resources | Members | The workspace |
| --- | --- | --- | --- |
| `viewer` | read | read | read |
| `member` | read, create, edit | read | read |
| `administrator` | read, create, edit, delete | read; add, invite, change and remove viewers and members, and make them nothing above member | read, rename |
| `owner` | as administrator | every role: only an owner appoints, invites, demotes or removes an administrator or an owner | as administrator, and transfer ownership |

- A workspace always keeps at least one owner: removing or demoting the last one is refused (409) until ownership is transferred.
- No one changes their own role or removes themselves (409), as in Warp's `/users`.
- The account's app-wide role (Warp's) does not open a workspace. **Default:** an app-wide `owner` or `administrator` may create workspaces; the creator becomes the workspace's owner.
- A role change or removal applies to the next request, and to an open live stream within its heartbeat.

## Which workspace a request is for

Every route of the four resources, their stats and the live stream acts in one workspace, which the request names itself:

1. the path prefix `/w/<id>` in front of `/api` (`/w/3/api/deals`), which the web sends by `setBase('/w/3')` from the generated client, so every call of a tab carries the workspace that tab shows; or
2. the header `X-Workspace: <id>`, for the mobile and integration API.

A request that names no workspace is answered 400 `Say which workspace: put /w/<id> in front of /api, or send X-Workspace.`; one naming a workspace the account is not a member of, or one that does not exist, 403 `Choose a workspace you belong to.`; one naming two different workspaces, 400.
The server never falls back to a remembered workspace, so a call sent before a switch acts, and answers, in the workspace it was sent for, and two tabs on two workspaces never mix.

The account's current workspace (`POST /api/workspaces/{id}/select`, read with `GET /api/workspaces/current`) is only the preference a new tab opens with: the last one selected while the account is still a member of it, or else the lowest-id workspace it belongs to.
Every route under `/api` takes the prefix, so one `setBase` serves the whole client, and a prefixed request is a member's: with no session it is 401, and from an account that is not a member of that workspace (or no longer is) 403, whatever the route, `/api/auth/*` included. Past that, the route decides as it does unprefixed: a workspace role grants nothing in `/api/auth/*`, where the app role still rules. Two routes are let through regardless, `POST /api/auth/logout` and `/api/auth/logout/everywhere`, so a removed member's tab can still sign out. The unprefixed routes are unchanged, so signing in and recovery never depend on a membership.

## Routes

### Workspaces (`app/workspaces`)

| Name | Route | Takes | Answers | Who |
| --- | --- | --- | --- | --- |
| `list` | `GET /api/workspaces` | | `[]WorkspaceView` (`id`, `name`, `role`, `current`) | any signed-in account: its own memberships |
| `create` | `POST /api/workspaces` | `{name}` | 201 `WorkspaceView` | app-wide owner or administrator (**default**) |
| `select` | `POST /api/workspaces/{id}/select` | | 200 `WorkspaceView` | a member of it |
| `current` | `GET /api/workspaces/current` | | `WorkspaceView`, or 403 as above | a member |
| `update` | `PATCH /api/workspaces/{id}` | `{name}` | `WorkspaceView` | administrator, owner |
| `members` | `GET /api/workspaces/{id}/members` | | `[]Member` (`user_id`, `email`, `name`, `role`) | any member |
| `add_member` | `POST /api/workspaces/{id}/members` | `{email, role}` | 201 `Member` | administrator (viewer or member), owner (any role) |
| `update_member` | `PATCH /api/workspaces/{id}/members/{user_id}` | `{role}` | `Member` | administrator (between viewer and member), owner (any role) |
| `remove_member` | `DELETE /api/workspaces/{id}/members/{user_id}` | | 204 | administrator (a viewer or member), owner (anyone) |

An administrator who gives or takes a role above member is answered 403 `Only an owner appoints administrators and owners.`.
`add_member` takes an address that already has an account (422 on `email` otherwise, `This address has no account yet; invite it first.`).

### Invitations

An invitation brings one address into one workspace with one role. It is made by an administrator (viewer or member) or an owner (any role), mailed as a link `<APP_URL>/invitation#token=<token>`, lasts 7 days from when it is made, works once, and can be revoked until it is used. The token is kept only as its hash; no route answers it, so it is only ever in the mail.

| Name | Route | Takes | Answers | Who |
| --- | --- | --- | --- | --- |
| `invitations` | `GET /api/workspaces/{id}/invitations` | | `[]WorkspaceInvitation` (`id`, `email`, `role`, `invited_by`, `expires_at`, `state`: `pending`, `accepted`, `revoked` or `expired`), newest first | administrator, owner |
| `invite` | `POST /api/workspaces/{id}/invitations` | `{email, role}` | 201 `WorkspaceInvitation`, and the mail | administrator (viewer or member), owner (any role) |
| `revoke_invitation` | `DELETE /api/workspaces/{id}/invitations/{invitation_id}` | | 204 | administrator (one for viewer or member), owner (any) |
| `invitation` | `POST /api/workspaces/invitation` | `{token}` | `InvitationView` (`workspace`, `email`, `role`, `has_account`) | anyone holding the token |
| `accept` | `POST /api/workspaces/invitation/accept` | `{token}` | `View` of the workspace joined | the signed-in account whose email is the invitation's |
| `accept_new` | `POST /api/workspaces/invitation/join` | `{token, password, name}` | 201 `View` | anyone holding the token of an address with no account yet |

- Inviting an address that is a member already, or that has a pending invitation to the workspace, is 409; revoke the pending one to send another.
- A token that does not exist, was used, was revoked or has expired is answered alike, 404 `This invitation link does not work any more; ask for a new one.`, so a token says nothing about a workspace it is not for.
- `accept` by an account whose email is not the invitation's is 403 `This invitation is for another address.`; `accept_new` for an address that has an account is 409 `This address has an account; sign in and accept.`.
- `accept_new` makes the account with the app-wide role `viewer` (which grants no workspace) and the membership in one transaction; the page then signs in with `POST /api/auth/login` and the password just chosen (Warp gives a module no way to start a session itself).
- Accepting or revoking an invitation that another request accepted or revoked first is answered as a link that does not work (404) or 204, never twice a membership.
- The page at `/invitation` (row `crm-ui-v13`) reads the token from the address's `#`, asks `invitation` what it is, and offers `accept` (signed in as that address), sign in, or `accept_new`.

### Ownership transfer

| Name | Route | Takes | Answers | Who |
| --- | --- | --- | --- | --- |
| `transfer` | `POST /api/workspaces/{id}/transfer` | `{user_id}` | `[]Member` of the workspace | an owner |

In one transaction the member `user_id` becomes an owner and the caller an administrator. It is the one way an owner gives up being one, so the last owner can leave only after a transfer. Transferring to oneself, or to an account that is not a member, is 409 or 404; another owner may still be demoted by an owner as before.

### The four resources

`/api/companies`, `/api/contacts`, `/api/deals` and `/api/activities` keep the six routes, names and shapes they have now (`list`, `all`, `show`, `create`, `update`, `remove`), so the generated client and `DataTable` are unchanged.
Each record answers `workspace_id`, read-only. Each route acts in the request's workspace:

- `list` and `all` hold only its records; a `filter[workspace_id]` sent is ignored;
- `show`, `update` and `remove` of a record in another workspace answer 404 with the same words as a record that does not exist (`No deal has id 7.`);
- `create` puts the record in the request's workspace;
- a relation (`company_id`, `contact_id`, `deal_id`) naming a record of another workspace is 422 on that field, with the words a missing one gets;
- `remove` needs `administrator` or `owner`.

`GET /api/deals/stats` adds up the request's workspace only.

## Live changes

Warp's `/api/live` topics are app-wide, so the four resources declare none there, and `/api/live?topic=deals` answers 404.
Instead `GET /api/workspaces/live?workspace=<id>` (no `/w/` prefix; Warp streams only on a plain path) streams that workspace only, to a member of it (403 otherwise), as server-sent events:

- `event: ready` first, then one event per committed change: `event: change`, `data: {"workspace_id":3,"resource":"deals","action":"updated","id":7}`, with `action` one of `created`, `updated`, `deleted`;
- `: ping` every 25 seconds, when membership is checked again: a removed member's stream ends;
- no replay: every connect starts with `ready`, the first and each after a reconnect, and a client reads its data again on each `ready`, so a change sent while it was away is not missed.

**For `crm-ui-v13`:** a `useWorkspaceLive(id, resources, onChange)` composable over `EventSource('/api/workspaces/live?workspace=' + id)` takes the place of `useLive` and of `DataTable`'s `live`; on a change, and on every `ready`, it refreshes what it shows (`web/live-stream.ts`, tested by `pnpm test:web`). Switching workspace calls `setBase('/w/' + id)`, closes the stream, clears cached lists and search results, drops any answer that arrives for the workspace left, and opens a new stream.
Until the switcher lands, `AppFrame` opens on the account's current workspace (`web/workspace.ts`), so the pages keep working.

## The upgrade

At start, before the app serves, the `workspaces` module:

1. once, in one transaction that ends by writing the marker `workspaces-1` to the table `crm_migrations` with `Main`'s id: makes the workspace `Main` and gives every account that exists then a membership of it with its app-wide role; with the marker written, this step never runs again;
2. at every start: puts every record of the four resources that has no workspace into `Main`, the workspace the marker names (never one guessed by id), keeping its id and relations (only records an older binary wrote have none).

So a second start changes nothing; a member removed, or an account made, after the upgrade is never given `Main` by a restart.
An account made later belongs to no workspace until it is added, with one exception: the app's first owner, made at setup on a new install, becomes the owner of `Main` when it is made while no workspace has any member.
After the upgrade, counts and stats are what they were.

## Acceptance (row `crm-isolation`)

The two-workspace workflow of the PRD runs end to end over the API and the live streams: one account in both workspaces with different roles and a viewer, through invitations, the sales workflow, aggregates, search and relation choices, ownership transfer, and a removal that takes effect for open sessions and streams.

## Not in this row

Tokens and integration credentials (`crm-api-v1`), webhooks (`crm-webhooks`), and the switcher and screens (`crm-ui-v13`).
