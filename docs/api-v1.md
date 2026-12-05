# CRM API, version 1

This is the contract of row `crm-api-v1` (plan `crm-workspaces`): the API a phone app and an integration use.
It builds on `docs/workspaces.md`, whose rules (workspaces, roles, scoping) it does not repeat.
Runnable examples are in `docs/examples/`; `go test ./app/workspaces -run V1` runs each against a server of its own, beside the tests that pin this contract (`app/workspaces/apiv1_test.go`).

## Address and version

Every route of version 1 is under `/api/v1`, and is the route of the same name under `/api` with the same input and answer.
Every answer under `/api/v1` carries the header `API-Version: 1`.
Version 1 changes only by additions: a new route, a new optional input, a new field in an answer.
Anything else (a field renamed, removed or retyped, a route removed, a rule tightened) is version 2, under `/api/v2`, while `/api/v1` keeps working.
The shapes below are pinned by `app/workspaces/apiv1_test.go`.
The web keeps calling `/api` and is not held to this contract.

## Signing in

A caller is one of two kinds, sent as `Authorization: Bearer <token>`.

### A person: a user token (the phone app)

A user token is `crmu_<secret>`, the secret 32 random bytes in base64url, kept only as its SHA-256.
It acts as its person, as far as two things allow, each read on every request:

- **the person's membership**: in each workspace, the role the person has there now (`docs/workspaces.md`); a role changed or a membership removed counts on the token's next request, and an account removed ends its tokens;
- **the token's own access**, chosen when it is made: `full`, which adds nothing to the membership, or `read`, which reads only: every create, update or delete through it is 403 `This token reads only.`, whatever the person's role.

The account's app role (Warp's) plays no part, so a person invited into a workspace, whose app role is `viewer`, does with a `full` token whatever the role in that workspace allows.

| Name | Route | Takes | Answers | Who |
| --- | --- | --- | --- | --- |
| `tokens` | `GET /api/v1/tokens` | | `[]Token`, newest first | the person, signed in |
| `create_token` | `POST /api/v1/tokens` | `{name, access, days}` | 201 `NewToken`: the `Token` and, once, `secret` | the person, signed in |
| `revoke_token` | `DELETE /api/v1/tokens/{token_id}` | | 204 | the person, signed in |
| `current_token` | `GET /api/v1/tokens/current` | | `{token: Token, user: {id, email, name}}` | the token |
| `end_token` | `DELETE /api/v1/tokens/current` | | 204: the token ends (the phone's sign-out) | the token |

- `Token` is `{id, name, prefix, access, created_at, expires_at, seen_at, revoked_at, state}`, `state` one of `active`, `revoked`, `expired`; `name` is 1 to 60 characters (the device), `access` is `full` or `read`, `days` is 1 to 365, 90 when 0.
- A revoked or expired token, or one of an account removed, is 401 `This token is not valid.`, at once.
- A token reaches the four resources, stats, live, `current_token` and `end_token`, and three workspace routes that read: `list`, `current` and `members`. Everything else needs the session, and through a token is 403 `Do this signed in, not with a token.`: every change of a workspace, its members, invitations, credentials or tokens, accepting an invitation, `select` (a phone names the workspace of each request, and keeps no preference on the account), and listing invitations, credentials or tokens. `/api/v1/auth` knows no such token (401).
- `end_token` is the one change a token makes, and every token may make it, `read` ones too: a device can always sign itself out.
- `tokens` answers every token of the person, newest first, however many there are.

The phone signs in in three calls (`docs/examples/mobile-sign-in.sh`):

1. `POST /api/v1/auth/login` with `{email, password}`, which answers the account and a session cookie;
2. `POST /api/v1/tokens` with that cookie and `{name, access, days}`, which answers the token once, in `secret`;
3. `POST /api/v1/auth/logout` with the cookie; from then on the phone sends the token alone, and signs out with `end_token`.

### Warp's API keys

When the app runs with `API_KEYS=on`, Warp's own keys (`wk_…`, made at `/api/auth/keys`) act as their person, the role the lower of the key's and the person's app role.
In a workspace, each action needs its role (the table of the four resources) both of the person's membership and of that capped role: a `viewer` key of an administrator reads, and every create, update or delete through it is 403 `This key's role does not allow this.`.
A key is not a session: Warp reads any `Authorization: Bearer` as a key and never as a cookie, and the CRM does the same, so a key is refused at every route the session alone may use, 403 `Do this signed in, not with a token.`, as a user token is, even when a session cookie is sent beside it.
A key therefore makes no user token and no credential, and cannot reach past its own role through one.

### A program: an integration credential

An integration credential is the workspace's, not a person's: `crmi_<secret>`, the secret 32 random bytes in base64url, kept only as its SHA-256.
It reaches only the workspace it was made in, only the actions it was given, and only the four resources (with stats and live for those it may read).
It is made, listed and revoked by an administrator or owner of the workspace, signed in with a session (not with a token):

| Name | Route | Takes | Answers |
| --- | --- | --- | --- |
| `credentials` | `GET /api/v1/workspaces/{id}/credentials` | | `[]Credential`, newest first |
| `create_credential` | `POST /api/v1/workspaces/{id}/credentials` | `{name, actions, days}` | 201 `NewCredential`: the `Credential` and, once, `secret` |
| `revoke_credential` | `DELETE /api/v1/workspaces/{id}/credentials/{credential_id}` | | 204 |

- `Credential` is `{id, name, prefix, actions, created_by, created_at, expires_at, seen_at, revoked_by, revoked_at, state}`: `prefix` is the token's first 12 characters, to tell credentials apart, `created_by` and `revoked_by` are email addresses, and `state` is `active`, `revoked` or `expired`.
- `actions` is a list of `<resource>:<action>`, the resource one of `companies`, `contacts`, `deals`, `activities` and the action one of `read`, `create`, `update`, `delete`; at least one, each at most once. `deals:read` also reads the deals' stats.
- `name` is 1 to 60 characters; `days` is 1 to 365, 90 when 0.
- A revoked or expired credential is refused at once, and stays in the list, with who revoked it and when, for the record; revoking one twice is 204.
- A credential's secret is in no answer but `create_credential`'s, and in no log.

A credential acts in its own workspace: the request needs no `X-Workspace` and no `/w/<id>`, and one naming another workspace is 403.
An action it was not given is 403 `This credential cannot do that.`; any route outside the four resources, stats and live refuses it, 401.
An unknown, revoked or expired credential is 401 `This credential is not valid.`.

## Choosing a workspace

A user token names the workspace of each request with `X-Workspace: <id>` (or `/w/<id>` in front of `/api/v1`), as `docs/workspaces.md` says; `GET /api/v1/workspaces` lists the person's workspaces and roles.
An integration credential needs neither.

## The four resources

`/api/v1/companies`, `/api/v1/contacts`, `/api/v1/deals` and `/api/v1/activities` each have six routes:

| Action | Route | Needs (person) | Needs (credential) |
| --- | --- | --- | --- |
| list | `GET /api/v1/<resource>` | viewer | `<resource>:read` |
| all (a picker's choices) | `GET /api/v1/<resource>/all?q=` | viewer | `<resource>:read` |
| show | `GET /api/v1/<resource>/{id}` | viewer | `<resource>:read` |
| create | `POST /api/v1/<resource>` | member | `<resource>:create` |
| update | `PATCH /api/v1/<resource>/{id}` (only the fields sent change) | member | `<resource>:update` |
| remove | `DELETE /api/v1/<resource>/{id}` | administrator | `<resource>:delete` |

`GET /api/v1/deals/stats` needs viewer, or `deals:read`.

### Lists: pages, sorting, search and filters

`list` takes `page` (from 1), `per_page` (1 to 100, 20 when not given; outside that, 422 on `per_page`), `sort` (a field, `-field` for descending), `q` (searched in the searchable fields) and `filter[<field>]=<value>` (each a filterable field), and answers:

```json
{"items": [ ... ], "total": 42, "page": 1, "per_page": 20}
```

`total` counts every record the query matches in the workspace; the last page is `ceil(total / per_page)`.

| Resource | Sortable | Searched by `q` | Filterable |
| --- | --- | --- | --- |
| companies | name, domain, industry, phone | name, domain, industry, phone, address | |
| contacts | first_name, last_name, email, phone, title, company_id | first_name, last_name, email, phone, title, notes | company_id |
| deals | title, amount, stage, close_date, company_id, contact_id, won_at | title, notes | stage, company_id, contact_id |
| activities | kind, subject, due_at, done, contact_id, deal_id | subject, body | kind, done, contact_id, deal_id |

`id`, `created_at` and `updated_at` sort every resource. A field that is not sortable or filterable is 400 on `sort` or on `filter[<field>]`.

### The records

Each record has `id`, `created_at`, `updated_at` and `workspace_id`, which are set by the server and never read from a body; times are RFC 3339 in UTC.

- Company: `name` (required, at most 120), `domain` (a URL), `industry`, `phone`, `address`.
- Contact: `first_name` (required, at most 80), `last_name` (at most 80), `email` (an address), `phone`, `title`, `company_id` (a company of the workspace, or null), `company` (`{id, name}`, read-only), `notes`.
- Deal: `title` (required, at most 160), `amount` (0 or more), `stage` (`lead`, `qualified`, `proposal`, `won`, `lost`), `close_date` (a date), `company_id`, `contact_id`, `company` and `contact` (read-only), `notes`, `won_at` (read-only: when it last became won, null when not known), `seen_stage` (read-only: the stage the server last saw, which tells a move into won from an edit of a deal won already; a client has no use for it).
- Activity: `kind` (`note`, `call`, `email`, `meeting`), `subject` (required, at most 200), `body`, `due_at` (the follow-up), `done`, `contact_id`, `deal_id`, `contact` and `deal` (read-only).

## Errors

Every error answers one shape, with its status:

```json
{"error": {"code": "validation", "message": "1 field needs attention.", "fields": {"title": "This is required."}}}
```

| Status | `code` | When |
| --- | --- | --- |
| 400 | `bad_request` | the request is malformed: a query value of the wrong type (`page=zero`), an unknown sort or filter, a body that is not JSON, no workspace named |
| 401 | `unauthorized` | no session or token, or one that is not valid |
| 403 | `forbidden` | the role or credential does not allow it, or the workspace is not the caller's |
| 404 | `not_found` | no such record in the workspace (a record of another workspace is answered the same way) |
| 409 | `conflict` | the change conflicts with the data: a record still linked from others, a duplicate |
| 422 | `validation` | a field of the body or the query breaks its rule (`per_page=101`); `fields` names each, by its JSON name, with what to fix |
| 413 | `too_large` | the body is over the limit |
| 415 | `unsupported_media_type` | a body that is not `application/json` |
| 429 | `rate_limited` | the rate limit; `Retry-After` says when to try again |
| 503 | `unavailable` | the server is busy or stopping; try again |

## Live changes

`GET /api/v1/workspaces/live?workspace=<id>` streams the workspace's changes as server-sent events (`docs/workspaces.md`, Live changes): `event: ready` on each connect, then `event: change` with `{workspace_id, resource, action, id}`.
A credential streams its own workspace (`?workspace=` may be left out) and only the changes of resources it may read; a user token, the workspaces the person belongs to. At each heartbeat (25 seconds) the stream checks its caller again: a credential or token revoked or expired, or a membership removed, ends it.
There is no replay: read the data again on every `ready`. Durable, signed deliveries to an address of your own are row `crm-webhooks`'s, which will add an example beside `subscribe-deals.sh`.

## Examples

Each reads `CRM_URL` (such as `http://localhost:8080`), `CRM_TOKEN` and, for a user token, `CRM_WORKSPACE`; each uses `curl` alone.

- `docs/examples/mobile-sign-in.sh`: the phone's three calls, then the token's first list.
- `docs/examples/list-contacts.sh`: every contact, page by page.
- `docs/examples/create-activity.sh`: a meeting on a deal with a follow-up date.
- `docs/examples/subscribe-deals.sh`: the deals' changes, as they happen.

## Not in this row

Webhooks (`crm-webhooks`) and the screens for credentials and tokens (`crm-ui-v13`).
