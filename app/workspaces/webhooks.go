package workspaces

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"
)

// webhookRow is a webhook as the table keeps it: resources and actions as
// text joined by commas, and the secret, which the server needs to sign with
// and no route answers but create's and rotate's (docs/webhooks.md).
type webhookRow struct {
	data.Record
	WorkspaceID int64      `json:"workspace_id" data:"filter"`
	URL         string     `json:"url"`
	Resources   string     `json:"resources"`
	Actions     string     `json:"actions"`
	Secret      string     `json:"secret"`
	Active      bool       `json:"active"`
	CreatedBy   int64      `json:"created_by"`
	RemovedAt   *time.Time `json:"removed_at"`
}

// eventRow is one committed change, with the id every delivery of it sends.
type eventRow struct {
	data.Record
	WorkspaceID int64     `json:"workspace_id"`
	EventID     string    `json:"event_id" warp:"unique"`
	Type        string    `json:"type"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	RecordID    int64     `json:"record_id"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// deliveryRow is one event owed to one webhook, bound to the address the
// webhook had when the event happened.
type deliveryRow struct {
	data.Record
	WorkspaceID int64      `json:"workspace_id" data:"filter"`
	WebhookID   int64      `json:"webhook_id" data:"filter"`
	EventRow    int64      `json:"event_row"`
	URL         string     `json:"url"`
	State       string     `json:"state" data:"filter"`
	Attempts    int        `json:"attempts"`
	LastStatus  int        `json:"last_status"`
	LastError   string     `json:"last_error"`
	NextAt      time.Time  `json:"next_at"`
	DeliveredAt *time.Time `json:"delivered_at"`
	Claim       string     `json:"claim"` // the attempt being made, which alone may record how it went
}

// auditRow is one entry of a workspace's audit.
type auditRow struct {
	data.Record
	WorkspaceID int64  `json:"workspace_id" data:"filter"`
	Actor       string `json:"actor"`
	Action      string `json:"action" data:"filter"`
	Target      string `json:"target"`
}

// Webhook is a webhook as its workspace's administrators see it, never with
// its secret.
type Webhook struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Resources []string  `json:"resources"`
	Actions   []string  `json:"actions"`
	Active    bool      `json:"active"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Failing   int       `json:"failing"`
}

// NewWebhook is a webhook with its secret, answered when it is made or its
// secret is replaced, and never again.
type NewWebhook struct {
	Webhook
	Secret string `json:"secret"`
}

// WebhookEvent is what a delivery's body says, and a Delivery's event.
type WebhookEvent struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	WorkspaceID int64     `json:"workspace_id"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	RecordID    int64     `json:"record_id"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// Delivery is one event owed to a webhook, and how its sending went.
type Delivery struct {
	ID          int64        `json:"id"`
	URL         string       `json:"url"`
	Event       WebhookEvent `json:"event"`
	State       string       `json:"state"`
	Attempts    int          `json:"attempts"`
	LastStatus  int          `json:"last_status"`
	LastError   string       `json:"last_error"`
	NextAt      time.Time    `json:"next_at"`
	DeliveredAt *time.Time   `json:"delivered_at"`
	CreatedAt   time.Time    `json:"created_at"`
}

// AuditEntry is one change of a workspace's credentials or webhooks, or a
// delivery that failed.
type AuditEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
}

type (
	webhookInput struct {
		ID        int64    `path:"id"`
		URL       string   `json:"url" warp:"required,max=2000"`
		Resources []string `json:"resources"`
		Actions   []string `json:"actions"`
	}
	webhookPatch struct {
		ID        int64     `path:"id"`
		WebhookID int64     `path:"webhook_id"`
		URL       *string   `json:"url" warp:"max=2000"`
		Resources *[]string `json:"resources"`
		Actions   *[]string `json:"actions"`
		Active    *bool     `json:"active"`
	}
	webhookID struct {
		ID        int64 `path:"id"`
		WebhookID int64 `path:"webhook_id"`
	}
	deliveriesInput struct {
		ID        int64 `path:"id"`
		WebhookID int64 `path:"webhook_id"`
		data.Query
	}
	deliveryID struct {
		ID         int64 `path:"id"`
		WebhookID  int64 `path:"webhook_id"`
		DeliveryID int64 `path:"delivery_id"`
	}
	auditInput struct {
		ID int64 `path:"id"`
		data.Query
	}
)

// The actions a webhook may choose.
var webhookActions = []string{"created", "updated", "deleted"}

func (m *module) webhookRoutes(app *warp.App) {
	m.webhooks = data.NewStore[webhookRow](m.db, "webhooks")
	m.events = data.NewStore[eventRow](m.db, "webhook_events")
	m.deliveries = data.NewStore[deliveryRow](m.db, "webhook_deliveries")
	m.audit = data.NewStore[auditRow](m.db, "workspace_audit")
	in := guard(m.db, "workspaces:read", false)
	const base = "/workspaces/{id}/webhooks"
	warp.Get(app, base, m.listWebhooks, warp.Name("webhooks"), in)
	warp.Post(app, base, m.createWebhook, warp.Name("create_webhook"), in)
	warp.Patch(app, base+"/{webhook_id}", m.updateWebhook, warp.Name("update_webhook"), in)
	warp.Post(app, base+"/{webhook_id}/secret", m.rotateWebhookSecret, warp.Name("rotate_webhook_secret"), warp.Status(http.StatusOK), in)
	warp.Delete(app, base+"/{webhook_id}", m.removeWebhook, warp.Name("remove_webhook"), in)
	warp.Get(app, base+"/{webhook_id}/deliveries", m.listDeliveries, warp.Name("webhook_deliveries"), in)
	warp.Post(app, base+"/{webhook_id}/deliveries/{delivery_id}/replay", m.replayDelivery, warp.Name("replay_delivery"), warp.Status(http.StatusAccepted), in)
	warp.Get(app, "/workspaces/{id}/audit", m.listAudit, warp.Name("audit"), in)
}

// redacted is an address without its query or fragment, where a receiver's
// own token often is: "?…" in their place.
func redacted(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(an address that does not parse)"
	}
	hidden := u.RawQuery != "" || u.Fragment != "" || u.ForceQuery
	u.RawQuery, u.Fragment, u.ForceQuery, u.User = "", "", false, nil
	if hidden {
		return u.String() + "?…"
	}
	return u.String()
}

// checkWebhookURL refuses an address that is not https, has no host, or
// carries a user or password.
func checkWebhookURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(raw) > 2000 {
		return warp.Invalid(map[string]string{"url": "Give an https:// address with a host, and no user or password in it."})
	}
	return nil
}

// checkList refuses a list that is empty, repeats an entry, or names one
// outside allowed; field is its JSON name.
func checkList(field string, list, allowed []string) error {
	if len(list) == 0 {
		return warp.Invalid(map[string]string{field: fmt.Sprintf("Choose at least one of %s.", strings.Join(allowed, ", "))})
	}
	seen := map[string]bool{}
	for _, v := range list {
		if !slices.Contains(allowed, v) {
			return warp.Invalid(map[string]string{field: fmt.Sprintf("%q is not one of %s.", v, strings.Join(allowed, ", "))})
		}
		if seen[v] {
			return warp.Invalid(map[string]string{field: fmt.Sprintf("%s is given twice; give each once.", v)})
		}
		seen[v] = true
	}
	return nil
}

// record writes an entry of workspace ws's audit, in the caller's
// transaction when there is one.
func record(ctx context.Context, db *data.DB, ws int64, actor, action, target string) error {
	now := db.Now().UTC().Format(storedTime)
	_, err := db.Exec(ctx, `INSERT INTO workspace_audit (created_at, updated_at, workspace_id, actor, action, target) VALUES (?, ?, ?, ?, ?, ?)`, now, now, ws, actor, action, target)
	return err
}

func hookTarget(r webhookRow) string { return fmt.Sprintf("webhook %d %s", r.ID, redacted(r.URL)) }

// webhookOf is webhook id of workspace ws, not removed, or a 404.
func (m *module) webhookOf(ctx context.Context, ws, id int64) (webhookRow, error) {
	r, err := m.webhooks.Get(ctx, id)
	if err != nil || r.WorkspaceID != ws || r.RemovedAt != nil {
		return webhookRow{}, warp.NotFound(fmt.Sprintf("No webhook of this workspace has id %d.", id))
	}
	return r, nil
}

func (m *module) webhookView(ctx context.Context, r webhookRow) (Webhook, error) {
	v := Webhook{ID: r.ID, URL: r.URL, Resources: strings.Split(r.Resources, ","), Actions: strings.Split(r.Actions, ","), Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	err := m.db.QueryRow(ctx, `SELECT COALESCE((SELECT email FROM users WHERE id = ?), ''), (SELECT COUNT(*) FROM webhook_deliveries WHERE webhook_id = ? AND state = 'failed')`, r.CreatedBy, r.ID).Scan(&v.CreatedBy, &v.Failing)
	return v, err
}

// admin is the signed-in administrator or owner of ws, in the transaction.
func (m *module) admin(ctx context.Context, ws int64) (Access, error) {
	if err := signedIn(ctx); err != nil {
		return Access{}, err
	}
	return m.authority(ctx, ws, "")
}

func (m *module) listWebhooks(ctx context.Context, in data.ID) ([]Webhook, error) {
	out := []Webhook{}
	if _, err := m.admin(ctx, in.ID); err != nil {
		return out, err
	}
	for page := 1; ; page++ {
		l, err := m.webhooks.List(ctx, data.Query{Filter: map[string]string{"workspace_id": fmt.Sprint(in.ID)}, Sort: "-id", Page: page, PerPage: 100})
		if err != nil {
			return out, err
		}
		for _, r := range l.Items {
			if r.RemovedAt != nil {
				continue
			}
			v, err := m.webhookView(ctx, r)
			if err != nil {
				return out, err
			}
			out = append(out, v)
		}
		if len(l.Items) == 0 || page*100 >= l.Total {
			return out, nil
		}
	}
}

func (m *module) createWebhook(ctx context.Context, in webhookInput) (NewWebhook, error) {
	if err := signedIn(ctx); err != nil {
		return NewWebhook{}, err
	}
	secret, err := newSecret("whsec_")
	if err != nil {
		return NewWebhook{}, err
	}
	var out NewWebhook
	err = m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		if err := checkWebhookURL(in.URL); err != nil {
			return err
		}
		if err := checkList("resources", in.Resources, credentialResources); err != nil {
			return err
		}
		if err := checkList("actions", in.Actions, webhookActions); err != nil {
			return err
		}
		r := webhookRow{WorkspaceID: in.ID, URL: strings.TrimSpace(in.URL), Resources: strings.Join(in.Resources, ","), Actions: strings.Join(in.Actions, ","), Secret: secret, Active: true, CreatedBy: a.User.ID}
		if err := m.webhooks.Create(ctx, &r); err != nil {
			return err
		}
		if err := record(ctx, m.db, in.ID, a.User.Email, "webhook.created", hookTarget(r)); err != nil {
			return err
		}
		v, err := m.webhookView(ctx, r)
		out = NewWebhook{Webhook: v, Secret: secret}
		return err
	})
	return out, err
}

// updateWebhook changes what was sent; a new address cancels the deliveries
// bound to the old one.
func (m *module) updateWebhook(ctx context.Context, in webhookPatch) (Webhook, error) {
	if err := signedIn(ctx); err != nil {
		return Webhook{}, err
	}
	var out Webhook
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		r, err := m.webhookOf(ctx, in.ID, in.WebhookID)
		if err != nil {
			return err
		}
		moved := false
		if in.URL != nil {
			if err := checkWebhookURL(*in.URL); err != nil {
				return err
			}
			next := strings.TrimSpace(*in.URL)
			moved, r.URL = next != r.URL, next
		}
		if in.Resources != nil {
			if err := checkList("resources", *in.Resources, credentialResources); err != nil {
				return err
			}
			r.Resources = strings.Join(*in.Resources, ",")
		}
		if in.Actions != nil {
			if err := checkList("actions", *in.Actions, webhookActions); err != nil {
				return err
			}
			r.Actions = strings.Join(*in.Actions, ",")
		}
		if in.Active != nil {
			r.Active = *in.Active
		}
		if r, err = m.webhooks.Update(ctx, r.ID, &r, []string{"url", "resources", "actions", "active"}); err != nil {
			return err
		}
		if moved {
			if _, err := m.db.Exec(ctx, `UPDATE webhook_deliveries SET state = 'cancelled', claim = '' WHERE webhook_id = ? AND state = 'pending'`, r.ID); err != nil {
				return err
			}
		}
		if err := record(ctx, m.db, in.ID, a.User.Email, "webhook.updated", hookTarget(r)); err != nil {
			return err
		}
		out, err = m.webhookView(ctx, r)
		return err
	})
	return out, err
}

func (m *module) rotateWebhookSecret(ctx context.Context, in webhookID) (NewWebhook, error) {
	if err := signedIn(ctx); err != nil {
		return NewWebhook{}, err
	}
	secret, err := newSecret("whsec_")
	if err != nil {
		return NewWebhook{}, err
	}
	var out NewWebhook
	err = m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		r, err := m.webhookOf(ctx, in.ID, in.WebhookID)
		if err != nil {
			return err
		}
		r.Secret = secret
		if r, err = m.webhooks.Update(ctx, r.ID, &r, []string{"secret"}); err != nil {
			return err
		}
		if err := record(ctx, m.db, in.ID, a.User.Email, "webhook.secret_rotated", hookTarget(r)); err != nil {
			return err
		}
		v, err := m.webhookView(ctx, r)
		out = NewWebhook{Webhook: v, Secret: secret}
		return err
	})
	return out, err
}

// removeWebhook takes a webhook out of the list and cancels what it is owed;
// its deliveries stay, for the record.
func (m *module) removeWebhook(ctx context.Context, in webhookID) (warp.None, error) {
	if err := signedIn(ctx); err != nil {
		return warp.None{}, err
	}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		r, err := m.webhookOf(ctx, in.ID, in.WebhookID)
		if err != nil {
			return err
		}
		now := m.db.Now().UTC().Format(storedTime)
		if _, err := m.db.Exec(ctx, `UPDATE webhooks SET removed_at = ?, active = ? WHERE id = ?`, now, false, r.ID); err != nil {
			return err
		}
		if _, err := m.db.Exec(ctx, `UPDATE webhook_deliveries SET state = 'cancelled', claim = '' WHERE webhook_id = ? AND state = 'pending'`, r.ID); err != nil {
			return err
		}
		return record(ctx, m.db, in.ID, a.User.Email, "webhook.removed", hookTarget(r))
	})
	return warp.None{}, err
}

func (m *module) deliveryView(ctx context.Context, r deliveryRow) (Delivery, error) {
	e, err := m.events.Get(ctx, r.EventRow)
	if err != nil {
		return Delivery{}, err
	}
	return Delivery{ID: r.ID, URL: redacted(r.URL), Event: e.view(), State: r.State, Attempts: r.Attempts, LastStatus: r.LastStatus, LastError: r.LastError, NextAt: r.NextAt, DeliveredAt: r.DeliveredAt, CreatedAt: r.CreatedAt}, nil
}

func (e eventRow) view() WebhookEvent {
	return WebhookEvent{ID: e.EventID, Type: e.Type, WorkspaceID: e.WorkspaceID, Resource: e.Resource, Action: e.Action, RecordID: e.RecordID, OccurredAt: e.OccurredAt}
}

func (m *module) listDeliveries(ctx context.Context, in deliveriesInput) (data.List[Delivery], error) {
	out := data.List[Delivery]{Items: []Delivery{}}
	if _, err := m.admin(ctx, in.ID); err != nil {
		return out, err
	}
	if _, err := m.webhookOf(ctx, in.ID, in.WebhookID); err != nil {
		return out, err
	}
	q := in.Query
	filter := map[string]string{}
	if s, ok := q.Filter["state"]; ok {
		filter["state"] = s
	}
	filter["workspace_id"], filter["webhook_id"] = fmt.Sprint(in.ID), fmt.Sprint(in.WebhookID)
	q.Filter = filter
	if q.Sort == "" {
		q.Sort = "-id"
	}
	l, err := m.deliveries.List(ctx, q)
	if err != nil {
		return out, err
	}
	out.Total, out.Page, out.PerPage = l.Total, l.Page, l.PerPage
	for _, r := range l.Items {
		d, err := m.deliveryView(ctx, r)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, d)
	}
	return out, nil
}

// replayDelivery sends a delivery again, from its first attempt, to its own
// address and with its own event.
func (m *module) replayDelivery(ctx context.Context, in deliveryID) (Delivery, error) {
	if err := signedIn(ctx); err != nil {
		return Delivery{}, err
	}
	var out Delivery
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		h, err := m.webhookOf(ctx, in.ID, in.WebhookID)
		if err != nil {
			return err
		}
		r, err := m.deliveries.Get(ctx, in.DeliveryID)
		if err != nil || r.WebhookID != h.ID {
			return warp.NotFound(fmt.Sprintf("No delivery of this webhook has id %d.", in.DeliveryID))
		}
		if r.State == "pending" {
			return warp.Conflict("This delivery is waiting to be sent already.")
		}
		now := m.db.Now()
		if _, err := m.db.Exec(ctx, `UPDATE webhook_deliveries SET state = 'pending', attempts = 0, next_at = ?, delivered_at = NULL, claim = '' WHERE id = ?`, now.UTC().Format(storedTime), r.ID); err != nil {
			return err
		}
		if err := record(ctx, m.db, in.ID, a.User.Email, "delivery.replayed", fmt.Sprintf("delivery %d of %s", r.ID, hookTarget(h))); err != nil {
			return err
		}
		if r, err = m.deliveries.Get(ctx, r.ID); err != nil {
			return err
		}
		out, err = m.deliveryView(ctx, r)
		return err
	})
	return out, err
}

func (m *module) listAudit(ctx context.Context, in auditInput) (data.List[AuditEntry], error) {
	out := data.List[AuditEntry]{Items: []AuditEntry{}}
	if _, err := m.admin(ctx, in.ID); err != nil {
		return out, err
	}
	q := in.Query
	filter := map[string]string{}
	if s, ok := q.Filter["action"]; ok {
		filter["action"] = s
	}
	filter["workspace_id"] = fmt.Sprint(in.ID)
	q.Filter = filter
	if q.Sort == "" {
		q.Sort = "-id"
	}
	l, err := m.audit.List(ctx, q)
	if err != nil {
		return out, err
	}
	out.Total, out.Page, out.PerPage = l.Total, l.Page, l.PerPage
	for _, r := range l.Items {
		out.Items = append(out.Items, AuditEntry{ID: r.ID, At: r.CreatedAt, Actor: r.Actor, Action: r.Action, Target: r.Target})
	}
	return out, nil
}
