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
| `administrator` | read, create, edit, delete | read, add, change, remove (not owners, nor above their own role) | read, rename |
| `owner` | as administrator | as administrator, and owners too | as administrator, and transfer ownership |

- A workspace always keeps at least one owner: removing or demoting the last one is refused (409).
- No one changes their own role or removes themselves (409), as in Warp's `/users`.
- The account's app-wide role (Warp's) does not open a workspace. **Default:** an app-wide `owner` or `administrator` may create workspaces; the creator becomes the workspace's owner.
- A role change or removal applies to the next request, and to an open live stream within its heartbeat.

## Which workspace a request is for

Every route of the four resources, their stats and the live stream acts in one workspace, the request's:

1. the header `X-Workspace: <id>`, when sent (for the mobile and integration API);
2. otherwise the account's current workspace, which `POST /api/workspaces/{id}/select` sets and the web uses.

With neither, or for a workspace the account is not a member of, the answer is 403 `Choose a workspace you belong to.`.
The web never sends the header: it selects, then reads.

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
| `add_member` | `POST /api/workspaces/{id}/members` | `{email, role}` | 201 `Member` | administrator, owner |
| `update_member` | `PATCH /api/workspaces/{id}/members/{user_id}` | `{role}` | `Member` | administrator, owner |
| `remove_member` | `DELETE /api/workspaces/{id}/members/{user_id}` | | 204 | administrator, owner |

`add_member` takes an address that already has an account (422 on `email` otherwise, `This address has no account yet; invite it first.`).
Invitations bound to a workspace, their expiry and revocation, and ownership transfer as its own step are row `crm-isolation`'s.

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
Instead `GET /api/workspaces/live` streams the request's workspace only, as server-sent events:

- `event: ready` first, then one event per committed change: `event: change`, `data: {"workspace_id":3,"resource":"deals","action":"updated","id":7}`, with `action` one of `created`, `updated`, `deleted`;
- `: ping` every 25 seconds, when membership is checked again: a removed member's stream ends;
- no replay: a client that reconnects reads its data again.

**For `crm-ui-v13`:** a `useWorkspaceLive(resources, onChange)` composable over `EventSource('/api/workspaces/live')` takes the place of `useLive` and of `DataTable`'s `live`; on a change it refreshes what it shows. Switching workspace closes the stream, clears cached lists and search results, and opens a new one.

## The upgrade

At start, before the app serves, the `workspaces` module:

1. makes the workspace `Main` if there is none;
2. puts every record of the four resources that has no workspace into the lowest-id workspace, keeping its id and relations;
3. gives every account without a membership in that workspace one, with its app-wide role.

Each step changes only what is missing, so a second start changes nothing.
After the upgrade, counts and stats are what they were.

## Not in this row

Workspace invitations and ownership transfer (`crm-isolation`), tokens and integration credentials (`crm-api-v1`), webhooks (`crm-webhooks`), and the switcher and screens (`crm-ui-v13`).
