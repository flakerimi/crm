# Webhooks

This is the contract of row `crm-webhooks` (plan `crm-workspaces`): signed notifications of a workspace's changes, sent to an address of the workspace's own, kept until they are delivered.
It builds on `docs/workspaces.md` and `docs/api-v1.md`, whose rules (workspaces, roles, callers, errors, the version) it does not repeat.
`go test ./app/workspaces -run Webhook` runs the tests that pin it (`app/workspaces/webhooks_test.go`).

## What is sent

Every change of a company, contact, deal or activity that commits is one **event**: the workspace, the resource, the action (`created`, `updated` or `deleted`), the record's id, when it happened, and an id of its own, `evt_` and 26 random characters, which never changes.
The event, and one **delivery** of it for each active webhook of the workspace that chose that resource and that action, are written in the transaction of the change itself: a change that rolls back sends nothing, and a change that commits is sent even if the server stops the moment after.
Another workspace's webhooks never hear of it.
A delivery is bound to the address its webhook had when the event happened: it is only ever sent there, a retry and a replay too.

A delivery is a `POST` to the webhook's address, with `Content-Type: application/json`, `User-Agent: CRM-Webhooks/1` and the body:

```json
{"id": "evt_01JEXAMPLE7Q3M4V9K2R8T6W0YZ", "type": "deal.updated", "workspace_id": 1, "resource": "deals", "action": "updated", "record_id": 7, "occurred_at": "2026-12-06T10:15:00Z"}
```

The body holds no field of the record: a receiver that wants the deal reads it with an integration credential (`GET /api/v1/deals/7`), so a notification never carries more than the receiver may read.
Every delivery of one event, a retry or a replay, has the same `id`, so a receiver keeps the ids it has handled and ignores one it has seen.
Deliveries are not ordered: two changes of one record may arrive in either order, and `occurred_at` tells them apart.

## Signatures

Each request carries three headers:

| Header | Value |
| --- | --- |
| `Webhook-Id` | the event's `id` |
| `Webhook-Timestamp` | when this attempt was sent, in whole seconds since 1970 (UTC) |
| `Webhook-Signature` | `v1=` and the lower-case hex of HMAC-SHA256, keyed with the webhook's secret, of the timestamp, a full stop and the body exactly as sent |

A receiver computes the signature over the body it received before it parses it, compares it in constant time, and refuses a timestamp more than 5 minutes from its clock; `docs/examples/verify-webhook.sh` does both.
A webhook's secret is `whsec_` and 32 random bytes in base64url. It is answered once, when the webhook is made or its secret is replaced, and is in no list, log, audit entry or delivery record; the server keeps it to sign with.

## Delivery and retries

A delivery succeeds when the address answers any 2xx within 10 seconds; what the answer's body says is not read.
It is tried again, later, when the attempt fails in a way that may pass: no connection, a timeout, a TLS failure, or a status of 408, 425, 429 or 5xx.
The waits after the first to the eighth failed attempt are 10 seconds, 1 minute, 5 minutes, 30 minutes, 2 hours, 6 hours, 12 hours and 24 hours; a 429 or 503 with `Retry-After` waits that long instead, if it is longer, up to 24 hours.
After the ninth attempt fails, or at once for any other status (a redirect is not followed and counts as one), the delivery is `failed`, and stays so until it is replayed.

The queue is in the database. At each start the server goes on with every delivery that is due, so a delivery owed while the server was down, or while the receiver was, is sent once both are up.
A delivery being sent when the server stopped is sent again: a receiver can get one event twice, never none.

Addresses are `https://` only. An address whose name resolves to a loopback, private, link-local, multicast or unspecified address is refused when it is sent to (a failure that is not retried, `This address is not public.`), so a webhook cannot reach the server's own network.

## Routes

Every route is under `/api/v1/workspaces/{id}` and needs an administrator or owner of that workspace, signed in with a session: a user token, a Warp key or a credential is 403 `Do this signed in, not with a token.`, as at the credentials (`docs/api-v1.md`).

| Name | Route | Takes | Answers |
| --- | --- | --- | --- |
| `webhooks` | `GET …/webhooks` | | `[]Webhook`, newest first |
| `create_webhook` | `POST …/webhooks` | `{url, resources, actions}` | 201 `NewWebhook`: the `Webhook` and, once, `secret` |
| `update_webhook` | `PATCH …/webhooks/{webhook_id}` | any of `{url, resources, actions, active}` | `Webhook` |
| `rotate_webhook_secret` | `POST …/webhooks/{webhook_id}/secret` | | `NewWebhook`, with the new `secret`; the old one signs nothing from then on |
| `remove_webhook` | `DELETE …/webhooks/{webhook_id}` | | 204; its deliveries not yet made are `cancelled` |
| `webhook_deliveries` | `GET …/webhooks/{webhook_id}/deliveries` | `page`, `per_page`, `filter[state]` | `{items: []Delivery, total, page, per_page}`, newest first |
| `replay_delivery` | `POST …/webhooks/{webhook_id}/deliveries/{delivery_id}/replay` | | 202 `Delivery`, `pending` and due now, with the same event |
| `audit` | `GET …/audit` | `page`, `per_page` | `{items: []AuditEntry, total, page, per_page}`, newest first |

- `Webhook` is `{id, url, resources, actions, active, created_by, created_at, updated_at, failing}`: `created_by` an email address, `failing` how many of its deliveries are `failed` now.
- `url` is an `https://` address of at most 2000 characters, with a host and no user or password; `resources` is one or more of `companies`, `contacts`, `deals`, `activities`, and `actions` one or more of `created`, `updated`, `deleted`, each at most once. Anything else is 422 on its field.
- A webhook made `active: false` gets no deliveries of the events while it is so; those it had go on. Made active again, it gets the events from then on: an event of the pause has no delivery, so there is nothing of it to replay.
- A new `url` cancels the webhook's deliveries not yet made, which were bound to the old address, so no earlier event goes to the new one; each stays listed with its own address, and a replay of it goes there, not to the new one.
- `Delivery` is `{id, url, event: {id, type, workspace_id, resource, action, record_id, occurred_at}, state, attempts, last_status, last_error, next_at, delivered_at, created_at}`: `url` the address it is bound to, shown without its query or fragment (`?…`); `state` one of `pending`, `delivered`, `failed`, `cancelled`; `last_status` the last answer's status (0 when there was none); `last_error` a sentence, such as `The address answered 500.` or `No answer within 10 seconds.`, never the answer's body.
- Replay acts on a delivery that exists: it sets one of any state but `pending` to `pending`, due now, its attempts from 0, the same event and the same address. A webhook removed has no replays (404).
- A webhook or delivery of another workspace is 404, as a record of one is.

## The audit

Every change of a workspace's integration credentials and webhooks is an entry of its audit, written with the change: `{id, at, actor, action, target}`, `actor` the email address of the person who made it, `target` the credential's or webhook's id and name, prefix or address.
The actions are `credential.created`, `credential.revoked`, `webhook.created`, `webhook.updated`, `webhook.secret_rotated`, `webhook.removed` and `delivery.replayed`; a delivery that ends `failed` is an entry too, `delivery.failed`, its actor `system`.
No entry holds a secret, and an address is written without its query or fragment, where a receiver's own token often is; no `last_error` holds the address at all.

## Examples

- `docs/examples/register-webhook.sh`: signs in, makes a webhook for the deals' changes, signs out, and prints the webhook's id and its secret.
- `docs/examples/verify-webhook.sh`: checks a delivery, given the secret, the three headers and the body: a timestamp of whole seconds within 5 minutes, the signature computed and compared (`hmac.compare_digest`) in one Python process, and the `id` of the body, parsed as JSON once verified, the same as `Webhook-Id`; it prints that id. It needs `python3`, its standard library alone.
- `docs/examples/subscribe-deals.sh` is the other way to hear of changes: a stream while connected, with nothing kept.

## Not in this row

The screens for webhooks, their deliveries and the audit (`crm-ui-v13`). A notification carrying the record's fields, ordering, and events of anything but the four resources.
