package workspaces_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flakerimi/weft/warp/auth/authtest"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/warptest"

	"crm/app/deals"
	"crm/app/workspaces"
)

// receiver is an https address that keeps what it is sent and answers the
// status it is told to.
type receiver struct {
	srv    *httptest.Server
	status atomic.Int32
	mu     sync.Mutex
	got    []sent
}

type sent struct {
	header http.Header
	body   []byte
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{}
	r.status.Store(http.StatusOK)
	r.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.got = append(r.got, sent{header: req.Header.Clone(), body: b})
		r.mu.Unlock()
		w.WriteHeader(int(r.status.Load()))
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *receiver) all() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sent(nil), r.got...)
}

// webhooksOn sends deliveries with the test servers' client, looks for due
// ones every 20 ms and waits waits between attempts (20 ms each when none).
func webhooksOn(t *testing.T, r *receiver, waits ...time.Duration) {
	t.Helper()
	if len(waits) == 0 {
		waits = []time.Duration{20 * time.Millisecond}
	}
	t.Cleanup(workspaces.SetWebhookClient(r.srv.Client()))
	t.Cleanup(workspaces.SetWebhookPace(20*time.Millisecond, waits...))
}

// eventually waits up to 5 seconds for ok.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited 5 s for %s", what)
}

func hooks(ws int64) string { return "/api/v1/workspaces/" + id(ws) + "/webhooks" }

func newWebhook(t *testing.T, c *warptest.Client, ws int64, url string, resources, actions []string) workspaces.NewWebhook {
	t.Helper()
	var h workspaces.NewWebhook
	c.Post(hooks(ws), map[string]any{"url": url, "resources": resources, "actions": actions}).Want(http.StatusCreated).JSON(&h)
	if !strings.HasPrefix(h.Secret, "whsec_") || h.URL != url || !h.Active {
		t.Fatalf("made %+v", h)
	}
	return h
}

func deliveriesOf(t *testing.T, c *warptest.Client, ws, hook int64, query string) data.List[workspaces.Delivery] {
	t.Helper()
	var l data.List[workspaces.Delivery]
	c.Get(hooks(ws) + "/" + id(hook) + "/deliveries" + query).Want(http.StatusOK).JSON(&l)
	return l
}

// signed checks one request's signature with secret and answers its event.
func signed(t *testing.T, s sent, secret string) workspaces.WebhookEvent {
	t.Helper()
	ts := s.header.Get("Webhook-Timestamp")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(s.body)
	if want := "v1=" + hex.EncodeToString(mac.Sum(nil)); s.header.Get("Webhook-Signature") != want {
		t.Errorf("signature %q, want %q", s.header.Get("Webhook-Signature"), want)
	}
	if n, err := strconv.ParseInt(ts, 10, 64); err != nil || time.Since(time.Unix(n, 0)).Abs() > time.Minute {
		t.Errorf("timestamp %q is not now", ts)
	}
	if s.header.Get("Content-Type") != "application/json" || s.header.Get("User-Agent") != "CRM-Webhooks/1" {
		t.Errorf("headers %v", s.header)
	}
	var e workspaces.WebhookEvent
	if err := json.Unmarshal(s.body, &e); err != nil {
		t.Fatalf("body %s: %v", s.body, err)
	}
	if s.header.Get("Webhook-Id") != e.ID || !strings.HasPrefix(e.ID, "evt_") || len(e.ID) != len("evt_")+26 {
		t.Errorf("Webhook-Id %q, event id %q", s.header.Get("Webhook-Id"), e.ID)
	}
	return e
}

// Who may make webhooks, and what a webhook may be.
func TestWebhookRoutes(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	r := newReceiver(t)
	h := newWebhook(t, c, a.ID, r.srv.URL+"/crm", []string{"deals"}, []string{"updated"})

	for field, body := range map[string]map[string]any{
		"url":        {"url": "http://example.com/crm", "resources": []string{"deals"}, "actions": []string{"updated"}},
		"url ":       {"url": "https://me:pw@example.com/crm", "resources": []string{"deals"}, "actions": []string{"updated"}},
		"url  ":      {"url": "https:///crm", "resources": []string{"deals"}, "actions": []string{"updated"}},
		"resources":  {"url": "https://example.com", "resources": []string{"users"}, "actions": []string{"updated"}},
		"resources ": {"url": "https://example.com", "resources": []string{}, "actions": []string{"updated"}},
		"actions":    {"url": "https://example.com", "resources": []string{"deals"}, "actions": []string{"updated", "updated"}},
		"actions ":   {"url": "https://example.com", "resources": []string{"deals"}, "actions": []string{"read"}},
	} {
		e := c.Post(hooks(a.ID), body).Want(http.StatusUnprocessableEntity).Error()
		if _, ok := e.Fields[strings.TrimSpace(field)]; !ok {
			t.Errorf("%v: fields %v, want %s", body, e.Fields, strings.TrimSpace(field))
		}
	}

	// The secret is answered once.
	list := c.Get(hooks(a.ID)).Want(http.StatusOK)
	if strings.Contains(string(list.Body), "whsec_") {
		t.Errorf("the list holds a secret: %s", list.Body)
	}
	var hs []workspaces.Webhook
	list.JSON(&hs)
	if len(hs) != 1 || hs[0].ID != h.ID || hs[0].CreatedBy != "owner@example.com" || hs[0].Failing != 0 {
		t.Errorf("listed %+v", hs)
	}
	var up workspaces.Webhook
	c.Patch(hooks(a.ID)+"/"+id(h.ID), map[string]any{"actions": []string{"created", "updated"}, "active": false}).Want(http.StatusOK).JSON(&up)
	if up.Active || len(up.Actions) != 2 || up.URL != h.URL {
		t.Errorf("updated %+v", up)
	}

	// Members, other workspaces' administrators and every token are refused.
	member, _ := joined(t, c, a.ID, "member")
	member.Get(hooks(a.ID)).Want(http.StatusForbidden)
	member.Post(hooks(a.ID), map[string]any{"url": "https://example.com", "resources": []string{"deals"}, "actions": []string{"updated"}}).Want(http.StatusForbidden)
	tok := newToken(t, c, "Phone", "full")
	wantMessage(t, bearer(c, "GET", hooks(a.ID), tok.Secret, a.ID, nil), http.StatusForbidden, "Do this signed in, not with a token.")
	wantMessage(t, bearer(c, "GET", "/api/v1/workspaces/"+id(a.ID)+"/audit", tok.Secret, a.ID, nil), http.StatusForbidden, "Do this signed in, not with a token.")
	cr := newCredential(t, c, a.ID, "Sync", "deals:read")
	bearer(c, "GET", hooks(a.ID), cr.Secret, 0, nil).Want(http.StatusUnauthorized)

	// Another workspace's webhook is not found.
	b := made(t, c, "Second")
	c.Get(hooks(b.ID) + "/" + id(h.ID) + "/deliveries").Want(http.StatusNotFound)
	c.Patch(hooks(b.ID)+"/"+id(h.ID), map[string]any{"active": true}).Want(http.StatusNotFound)

	c.Delete(hooks(a.ID) + "/" + id(h.ID)).Want(http.StatusNoContent)
	c.Get(hooks(a.ID)).Want(http.StatusOK).JSON(&hs)
	if len(hs) != 0 {
		t.Errorf("a removed webhook is listed: %+v", hs)
	}
}

// A deal changed in a workspace reaches that workspace's webhook for that
// resource and action alone, signed, with no field of the record.
func TestWebhookDeliversItsWorkspaceOnly(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	b := made(t, c, "Second")
	ra, rb := newReceiver(t), newReceiver(t)
	webhooksOn(t, ra)
	ha := newWebhook(t, c, a.ID, ra.srv.URL, []string{"deals"}, []string{"updated"})
	newWebhook(t, c, b.ID, rb.srv.URL, []string{"deals", "contacts"}, []string{"created", "updated", "deleted"})

	var d deals.Deal
	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "Big", "stage": "lead"}).Want(http.StatusCreated).JSON(&d)
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Not a deal"}).Want(http.StatusCreated)
	c.Patch(in(a.ID)+"/api/deals/"+id(d.ID), map[string]any{"stage": "won"}).Want(http.StatusOK)
	eventually(t, "the update's delivery", func() bool { return len(ra.all()) > 0 })
	time.Sleep(100 * time.Millisecond) // room for a wrong second one

	got := ra.all()
	if len(got) != 1 {
		t.Fatalf("a's receiver got %d requests, want the update's alone", len(got))
	}
	e := signed(t, got[0], ha.Secret)
	if e.Type != "deal.updated" || e.WorkspaceID != a.ID || e.Resource != "deals" || e.Action != "updated" || e.RecordID != d.ID || e.OccurredAt.IsZero() {
		t.Errorf("event %+v", e)
	}
	if strings.Contains(string(got[0].body), "Big") || strings.Contains(string(got[0].body), "won") {
		t.Errorf("the body holds the record's fields: %s", got[0].body)
	}
	if n := len(rb.all()); n != 0 {
		t.Errorf("another workspace's receiver got %d requests", n)
	}
	l := deliveriesOf(t, c, a.ID, ha.ID, "")
	if l.Total != 1 || l.Items[0].State != "delivered" || l.Items[0].Attempts != 1 || l.Items[0].LastStatus != 200 || l.Items[0].Event.ID != e.ID || l.Items[0].DeliveredAt == nil {
		t.Errorf("deliveries %+v", l)
	}

	// An inactive webhook gets nothing new; a removed one nothing at all.
	c.Patch(hooks(a.ID)+"/"+id(ha.ID), map[string]any{"active": false}).Want(http.StatusOK)
	c.Patch(in(a.ID)+"/api/deals/"+id(d.ID), map[string]any{"title": "Bigger"}).Want(http.StatusOK)
	time.Sleep(150 * time.Millisecond)
	if n := len(ra.all()); n != 1 {
		t.Errorf("an inactive webhook got %d requests", n)
	}
}

// The acceptance of the row: a receiver down, the server restarted, the
// delivery retried until it lands, then replayed, every time with the
// event's first id, so the receiver keeps one.
func TestWebhookOutageRestartRetryReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "test.db")
	c := startOn(t, path)
	a := owned(t, c)
	r := newReceiver(t)
	// Two quick retries, then room for the restart before the third.
	webhooksOn(t, r, 30*time.Millisecond, 30*time.Millisecond, 400*time.Millisecond)
	h := newWebhook(t, c, a.ID, r.srv.URL, []string{"deals"}, []string{"updated"})
	var d deals.Deal
	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "Big", "stage": "lead"}).Want(http.StatusCreated).JSON(&d)

	r.status.Store(http.StatusServiceUnavailable)
	c.Patch(in(a.ID)+"/api/deals/"+id(d.ID), map[string]any{"stage": "won"}).Want(http.StatusOK)
	eventually(t, "two failed attempts", func() bool { return len(r.all()) >= 2 })
	if err := c.App.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}

	// The restart: the queue is in the database, and the new server's worker
	// goes on with it, while the receiver is still down.
	again := signIn(startOn(t, path), "owner@example.com")
	n := len(r.all())
	eventually(t, "a retry after the restart", func() bool { return len(r.all()) > n })
	l := deliveriesOf(t, again, a.ID, h.ID, "")
	if l.Total != 1 || l.Items[0].State != "pending" || l.Items[0].LastStatus != 503 || l.Items[0].LastError != "The address answered 503." || l.Items[0].DeliveredAt != nil {
		t.Fatalf("while the receiver is down: %+v", l)
	}

	r.status.Store(http.StatusOK)
	eventually(t, "the delivery once the receiver is back", func() bool {
		return deliveriesOf(t, again, a.ID, h.ID, "").Items[0].State == "delivered"
	})
	first := deliveriesOf(t, again, a.ID, h.ID, "").Items[0]

	var replayed workspaces.Delivery
	again.Post(hooks(a.ID)+"/"+id(h.ID)+"/deliveries/"+id(first.ID)+"/replay", nil).Want(http.StatusAccepted).JSON(&replayed)
	if replayed.State != "pending" || replayed.Attempts != 0 || replayed.Event.ID != first.Event.ID {
		t.Errorf("replayed %+v", replayed)
	}
	n = len(r.all())
	eventually(t, "the replay", func() bool { return len(r.all()) > n })

	ids := map[string]bool{}
	for _, s := range r.all() {
		ids[signed(t, s, h.Secret).ID] = true
	}
	if len(ids) != 1 || !ids[first.Event.ID] {
		t.Errorf("the receiver saw event ids %v, want %s alone", ids, first.Event.ID)
	}
}

// Another 4xx fails at once; a 5xx, after the last attempt; each failure is
// in the audit, by system, and counted on its webhook.
func TestWebhookFailures(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	gone, down := newReceiver(t), newReceiver(t)
	gone.status.Store(http.StatusNotFound)
	down.status.Store(http.StatusInternalServerError)
	webhooksOn(t, gone, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)
	hg := newWebhook(t, c, a.ID, gone.srv.URL, []string{"contacts"}, []string{"created"})
	hd := newWebhook(t, c, a.ID, down.srv.URL, []string{"contacts"}, []string{"created"})
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann"}).Want(http.StatusCreated)

	eventually(t, "both to fail", func() bool {
		return deliveriesOf(t, c, a.ID, hg.ID, "?filter[state]=failed").Total == 1 && deliveriesOf(t, c, a.ID, hd.ID, "?filter[state]=failed").Total == 1
	})
	g := deliveriesOf(t, c, a.ID, hg.ID, "").Items[0]
	if g.Attempts != 1 || g.LastStatus != 404 || g.LastError != "The address answered 404." || len(gone.all()) != 1 {
		t.Errorf("a 404: %+v, %d requests", g, len(gone.all()))
	}
	d := deliveriesOf(t, c, a.ID, hd.ID, "").Items[0]
	if d.Attempts != 9 || len(down.all()) != 9 {
		t.Errorf("a 500: %d attempts, %d requests, want 9", d.Attempts, len(down.all()))
	}
	if deliveriesOf(t, c, a.ID, hd.ID, "?filter[state]=pending").Total != 0 {
		t.Error("filter[state]=pending lists a failed delivery")
	}
	var hs []workspaces.Webhook
	c.Get(hooks(a.ID)).Want(http.StatusOK).JSON(&hs)
	for _, h := range hs {
		if h.Failing != 1 {
			t.Errorf("webhook %d is failing %d, want 1", h.ID, h.Failing)
		}
	}
	var audit data.List[workspaces.AuditEntry]
	c.Get("/api/v1/workspaces/" + id(a.ID) + "/audit?filter[action]=delivery.failed").Want(http.StatusOK).JSON(&audit)
	failed := 0
	for _, e := range audit.Items {
		if e.Action == "delivery.failed" && e.Actor == "system" {
			failed++
		}
	}
	if failed != 2 {
		t.Errorf("audit %+v, want two delivery.failed by system", audit.Items)
	}
}

// Without the test's client, an address that is not public is refused when
// it is sent to, and not tried again.
func TestWebhookRefusesAddressesThatAreNotPublic(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	r := newReceiver(t) // on 127.0.0.1
	t.Cleanup(workspaces.SetWebhookPace(20*time.Millisecond, 20*time.Millisecond))
	h := newWebhook(t, c, a.ID, r.srv.URL, []string{"contacts"}, []string{"created"})
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann"}).Want(http.StatusCreated)
	eventually(t, "the refusal", func() bool { return deliveriesOf(t, c, a.ID, h.ID, "").Items[0].State == "failed" })
	d := deliveriesOf(t, c, a.ID, h.ID, "").Items[0]
	if d.Attempts != 1 || d.LastError != "This address is not public." || len(r.all()) != 0 {
		t.Errorf("%+v, %d requests", d, len(r.all()))
	}
}

// The audit has every change of credentials and webhooks, by whom, and no
// secret; a secret replaced signs nothing from then on.
func TestWebhookAudit(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	r := newReceiver(t)
	webhooksOn(t, r)
	cr := newCredential(t, c, a.ID, "Sync", "deals:read")
	c.Delete("/api/v1/workspaces/" + id(a.ID) + "/credentials/" + id(cr.ID)).Want(http.StatusNoContent)
	h := newWebhook(t, c, a.ID, r.srv.URL, []string{"contacts"}, []string{"created"})
	c.Patch(hooks(a.ID)+"/"+id(h.ID), map[string]any{"resources": []string{"contacts", "deals"}}).Want(http.StatusOK)
	var rotated workspaces.NewWebhook
	c.Post(hooks(a.ID)+"/"+id(h.ID)+"/secret", nil).Want(http.StatusOK).JSON(&rotated)
	if rotated.Secret == h.Secret || !strings.HasPrefix(rotated.Secret, "whsec_") {
		t.Fatalf("rotated to %q", rotated.Secret)
	}
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann"}).Want(http.StatusCreated)
	eventually(t, "the delivery", func() bool { return len(r.all()) == 1 })
	signed(t, r.all()[0], rotated.Secret)
	d := deliveriesOf(t, c, a.ID, h.ID, "").Items[0]
	c.Post(hooks(a.ID)+"/"+id(h.ID)+"/deliveries/"+id(d.ID)+"/replay", nil).Want(http.StatusAccepted)
	c.Delete(hooks(a.ID) + "/" + id(h.ID)).Want(http.StatusNoContent)

	res := c.Get("/api/v1/workspaces/" + id(a.ID) + "/audit").Want(http.StatusOK)
	for _, secret := range []string{cr.Secret, h.Secret, rotated.Secret} {
		if strings.Contains(string(res.Body), secret) {
			t.Errorf("the audit holds a secret: %s", res.Body)
		}
	}
	var audit data.List[workspaces.AuditEntry]
	res.JSON(&audit)
	var actions []string
	for i := len(audit.Items) - 1; i >= 0; i-- {
		e := audit.Items[i]
		if e.Actor != "owner@example.com" {
			t.Errorf("%s by %q", e.Action, e.Actor)
		}
		actions = append(actions, e.Action)
	}
	want := "credential.created credential.revoked webhook.created webhook.updated webhook.secret_rotated delivery.replayed webhook.removed"
	if got := strings.Join(actions, " "); got != want {
		t.Errorf("audit %s, want %s", got, want)
	}
}

// register-webhook.sh makes a webhook, and verify-webhook.sh accepts what it
// is sent and refuses it changed.
func TestWebhookExamplesRun(t *testing.T) {
	for _, tool := range []string{"curl", "python3"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	c := start(t)
	a := owned(t, c)
	r := newReceiver(t)
	webhooksOn(t, r)
	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()
	dir, _ := filepath.Abs("../../docs/examples")
	run := func(name string, stdin []byte, env ...string) (string, error) {
		cmd := exec.Command("bash", filepath.Join(dir, name))
		cmd.Env = append(os.Environ(), append([]string{"CRM_URL=" + srv.URL}, env...)...)
		cmd.Stdin = strings.NewReader(string(stdin))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run("register-webhook.sh", nil, "CRM_EMAIL=owner@example.com", "CRM_PASSWORD="+authtest.Password, "CRM_WORKSPACE="+id(a.ID), "WEBHOOK_URL="+r.srv.URL+"/crm")
	if err != nil {
		t.Fatalf("register-webhook.sh: %v\n%s", err, out)
	}
	hookID, secret, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if _, err := strconv.ParseInt(hookID, 10, 64); err != nil || !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("register-webhook.sh printed %q", out)
	}

	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "Example", "stage": "lead"}).Want(http.StatusCreated)
	eventually(t, "the delivery", func() bool { return len(r.all()) == 1 })
	s := r.all()[0]
	env := []string{"WEBHOOK_SECRET=" + secret, "WEBHOOK_ID=" + s.header.Get("Webhook-Id"), "WEBHOOK_TIMESTAMP=" + s.header.Get("Webhook-Timestamp"), "WEBHOOK_SIGNATURE=" + s.header.Get("Webhook-Signature")}
	if out, err := run("verify-webhook.sh", s.body, env...); err != nil || strings.TrimSpace(out) != "ok "+s.header.Get("Webhook-Id") {
		t.Errorf("verify-webhook.sh on the delivery: %v, %q", err, out)
	}
	if out, err := run("verify-webhook.sh", append(s.body, ' '), env...); err == nil {
		t.Errorf("verify-webhook.sh accepted a changed body: %q", out)
	}

	// A timestamp that is not a bounded decimal is refused before any sum,
	// and an id header that is not the body's is refused.
	for _, ts := range []string{"", "12abc", "-5", "0x10", "1e3", "08", "99999999999999999999", "$(date)", " 1"} {
		bad := append([]string(nil), env...)
		bad[2] = "WEBHOOK_TIMESTAMP=" + ts
		if out, err := run("verify-webhook.sh", s.body, bad...); err == nil || strings.Contains(out, "syntax error") || strings.Contains(out, "value too great") {
			t.Errorf("verify-webhook.sh with the timestamp %q: %v, %q", ts, err, out)
		}
	}
	other := append([]string(nil), env...)
	other[1] = "WEBHOOK_ID=evt_AAAAAAAAAAAAAAAAAAAAAAAAAA"
	if out, err := run("verify-webhook.sh", s.body, other...); err == nil || strings.Contains(out, "ok ") {
		t.Errorf("verify-webhook.sh accepted an id header that is not the body's: %q", out)
	}
}

// A change that rolls back queues nothing: the event and its deliveries are
// written in the change's own transaction.
func TestWebhookQueuedWithTheChange(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	r := newReceiver(t)
	webhooksOn(t, r)
	h := newWebhook(t, c, a.ID, r.srv.URL, []string{"contacts"}, []string{"created", "updated"})
	t.Cleanup(workspaces.SetAfterQueue(func() error { return errors.New("the change fails after its event is queued") }))
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Never"}).Want(http.StatusInternalServerError)
	workspaces.SetAfterQueue(nil)
	var l data.List[map[string]any]
	c.Get(in(a.ID) + "/api/contacts").Want(http.StatusOK).JSON(&l)
	if l.Total != 0 {
		t.Errorf("the contact was kept: %+v", l)
	}
	time.Sleep(100 * time.Millisecond)
	if d := deliveriesOf(t, c, a.ID, h.ID, ""); d.Total != 0 || len(r.all()) != 0 {
		t.Errorf("a change rolled back queued %+v and sent %d", d, len(r.all()))
	}
}

// A new address cancels what was bound to the old one; a replay of it goes
// to the old address, and the address's query is in no audit entry.
func TestWebhookURLChange(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	old, next := newReceiver(t), newReceiver(t)
	webhooksOn(t, old, 30*time.Millisecond, 2*time.Second)
	old.status.Store(http.StatusServiceUnavailable)
	h := newWebhook(t, c, a.ID, old.srv.URL+"/in?token=s3cret-old", []string{"contacts"}, []string{"created"})
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann"}).Want(http.StatusCreated)
	eventually(t, "a failed attempt", func() bool { return len(old.all()) >= 1 })

	c.Patch(hooks(a.ID)+"/"+id(h.ID), map[string]any{"url": next.srv.URL + "/in?token=s3cret-new"}).Want(http.StatusOK)
	d := deliveriesOf(t, c, a.ID, h.ID, "").Items[0]
	if d.State != "cancelled" || d.URL != old.srv.URL+"/in?…" {
		t.Errorf("after the new address: %+v", d)
	}
	time.Sleep(100 * time.Millisecond)
	if n := len(next.all()); n != 0 {
		t.Errorf("the new address got %d requests of an earlier event", n)
	}

	old.status.Store(http.StatusOK)
	n := len(old.all())
	c.Post(hooks(a.ID)+"/"+id(h.ID)+"/deliveries/"+id(d.ID)+"/replay", nil).Want(http.StatusAccepted)
	eventually(t, "the replay to the old address", func() bool { return len(old.all()) > n })
	if got := old.all()[len(old.all())-1]; signed(t, got, h.Secret).ID != d.Event.ID {
		t.Error("the replay is another event")
	}
	if n := len(next.all()); n != 0 {
		t.Errorf("the replay went to the new address (%d requests)", n)
	}

	// New events go to the new address.
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Bo"}).Want(http.StatusCreated)
	eventually(t, "the new address's delivery", func() bool { return len(next.all()) == 1 })

	audit := c.Get("/api/v1/workspaces/" + id(a.ID) + "/audit").Want(http.StatusOK)
	if strings.Contains(string(audit.Body), "s3cret") {
		t.Errorf("the audit holds an address's query: %s", audit.Body)
	}
	for _, d := range deliveriesOf(t, c, a.ID, h.ID, "").Items {
		if strings.Contains(d.URL+d.LastError, "s3cret") {
			t.Errorf("a delivery shows an address's query: %+v", d)
		}
	}
}

// An attempt answered after its delivery was cancelled and replayed records
// nothing: only the claim it was sent under may settle it. The first attempt
// is held between its answer (500) and its record while the delivery is
// cancelled by a new address and replayed; the replay's attempt is then its
// first, and lands.
func TestWebhookLateCompletionKeepsTheReplay(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	r := newReceiver(t)
	webhooksOn(t, r)
	r.status.Store(http.StatusInternalServerError)
	answered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	t.Cleanup(workspaces.SetBeforeSettle(func() {
		held := false
		once.Do(func() { held = true })
		if held {
			close(answered)
			<-release
		}
	}))
	h := newWebhook(t, c, a.ID, r.srv.URL+"/old", []string{"contacts"}, []string{"created"})
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann"}).Want(http.StatusCreated)
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first attempt was not made")
	}

	// While it is held: a new address cancels it, and a replay makes it
	// pending again, from its first attempt.
	c.Patch(hooks(a.ID)+"/"+id(h.ID), map[string]any{"url": r.srv.URL + "/new"}).Want(http.StatusOK)
	d := deliveriesOf(t, c, a.ID, h.ID, "").Items[0]
	if d.State != "cancelled" {
		t.Fatalf("after the new address: %+v", d)
	}
	r.status.Store(http.StatusOK)
	c.Post(hooks(a.ID)+"/"+id(h.ID)+"/deliveries/"+id(d.ID)+"/replay", nil).Want(http.StatusAccepted)
	close(release)

	eventually(t, "the replay to land", func() bool { return deliveriesOf(t, c, a.ID, h.ID, "").Items[0].State == "delivered" })
	got := deliveriesOf(t, c, a.ID, h.ID, "").Items[0]
	if got.Attempts != 1 || got.LastStatus != 200 || got.LastError != "" {
		t.Errorf("the late answer overwrote the replay: %+v", got)
	}
	if n := len(r.all()); n != 2 {
		t.Errorf("the receiver got %d requests, want the first and the replay's", n)
	}
}
