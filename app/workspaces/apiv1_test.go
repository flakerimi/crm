package workspaces_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/auth/authtest"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/warptest"

	"crm/app"
	"crm/app/deals"
	"crm/app/workspaces"
)

// bearer sends method path as a program does: the token as a bearer, the
// workspace (when not 0) as X-Workspace, the body as JSON.
func bearer(c *warptest.Client, method, path, token string, ws int64, body any) *warptest.Response {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, "http://warptest.local"+path, rd)
	r.Header.Set("Origin", "http://warptest.local")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if ws != 0 {
		r.Header.Set("X-Workspace", id(ws))
	}
	return c.Fork().Do(r)
}

// newToken makes a user token with access as the signed-in c.
func newToken(t *testing.T, c *warptest.Client, name, access string) workspaces.NewToken {
	t.Helper()
	var tok workspaces.NewToken
	c.Post("/api/v1/tokens", map[string]any{"name": name, "access": access}).Want(http.StatusCreated).JSON(&tok)
	if !strings.HasPrefix(tok.Secret, "crmu_") || tok.Access != access || tok.State != "active" {
		t.Fatalf("made %+v", tok)
	}
	return tok
}

// newCredential makes an integration credential of workspace ws as c.
func newCredential(t *testing.T, c *warptest.Client, ws int64, name string, actions ...string) workspaces.NewCredential {
	t.Helper()
	var cr workspaces.NewCredential
	c.Post("/api/v1/workspaces/"+id(ws)+"/credentials", map[string]any{"name": name, "actions": actions}).Want(http.StatusCreated).JSON(&cr)
	if !strings.HasPrefix(cr.Secret, "crmi_") || !slices.Equal(cr.Actions, actions) || cr.State != "active" {
		t.Fatalf("made %+v", cr)
	}
	return cr
}

func wantMessage(t *testing.T, r *warptest.Response, status int, message string) {
	t.Helper()
	if e := r.Want(status).Error(); e.Message != message {
		t.Errorf("%d says %q, want %q", status, e.Message, message)
	}
}

// Version 1 is /api under /api/v1, with its header; the web's /api has none.
func TestV1IsTheAPIUnderItsVersion(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	c.Post(in(a.ID)+"/api/v1/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated)
	r := c.Get(in(a.ID) + "/api/v1/companies").Want(http.StatusOK)
	if r.Header.Get("API-Version") != "1" {
		t.Errorf("API-Version is %q", r.Header.Get("API-Version"))
	}
	plain := c.Get(in(a.ID) + "/api/companies").Want(http.StatusOK)
	if plain.Header.Get("API-Version") != "" || !bytes.Equal(plain.Body, r.Body) {
		t.Errorf("/api answers %s with %q, /api/v1 %s", plain.Body, plain.Header.Get("API-Version"), r.Body)
	}
	if c.Get("/api/v1/workspaces").Want(http.StatusOK).Header.Get("API-Version") != "1" {
		t.Error("an error-free workspace route lacks the header")
	}
	if c.Get("/api/v1/companies").Want(http.StatusBadRequest).Header.Get("API-Version") != "1" {
		t.Error("an error lacks the header")
	}
}

// The shapes of version 1 that clients read are pinned: a list's envelope,
// each record's fields, and the error.
func TestV1Shapes(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	A := in(a.ID) + "/api/v1"
	var co map[string]any
	c.Post(A+"/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated).JSON(&co)
	var ct map[string]any
	c.Post(A+"/contacts", map[string]any{"first_name": "Ann", "company_id": co["id"]}).Want(http.StatusCreated).JSON(&ct)
	var d map[string]any
	c.Post(A+"/deals", map[string]any{"title": "Big", "stage": "lead", "contact_id": ct["id"]}).Want(http.StatusCreated).JSON(&d)
	var ac map[string]any
	c.Post(A+"/activities", map[string]any{"kind": "call", "subject": "Hi", "deal_id": d["id"]}).Want(http.StatusCreated).JSON(&ac)
	keysOf := func(m map[string]any) string {
		out := []string{}
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return strings.Join(out, ",")
	}
	base := "created_at,id,updated_at,workspace_id"
	for name, tc := range map[string]struct {
		got  map[string]any
		want string
	}{
		"company":  {co, "address,domain,industry,name,phone"},
		"contact":  {ct, "company,company_id,email,first_name,last_name,notes,phone,title"},
		"deal":     {d, "amount,close_date,company_id,contact,contact_id,notes,seen_stage,stage,title,won_at"},
		"activity": {ac, "body,contact_id,deal,deal_id,done,due_at,kind,subject"},
	} {
		want := strings.Split(base+","+tc.want, ",")
		slices.Sort(want)
		if got := keysOf(tc.got); got != strings.Join(want, ",") {
			t.Errorf("a %s has %s, want %s", name, got, strings.Join(want, ","))
		}
	}
	var l map[string]any
	c.Get(A + "/contacts").Want(http.StatusOK).JSON(&l)
	if got := keysOf(l); got != "items,page,per_page,total" {
		t.Errorf("a list has %s", got)
	}
	var e map[string]map[string]any
	r := c.Post(A+"/deals", map[string]any{"stage": "nowhere"}).Want(http.StatusUnprocessableEntity)
	if err := json.Unmarshal(r.Body, &e); err != nil || e["error"]["code"] != "validation" {
		t.Fatalf("an invalid deal answers %s", r.Body)
	}
	fields, _ := e["error"]["fields"].(map[string]any)
	if fields["title"] == nil || fields["stage"] == nil {
		t.Errorf("the fields named are %v", fields)
	}
}

// Pages: per_page and page split total, the last page holds the rest; a
// sort or filter on a field that has none, and a per_page out of range, are
// refused.
func TestV1Pages(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	A := in(a.ID) + "/api/v1"
	for i := range 25 {
		c.Post(A+"/contacts", map[string]any{"first_name": fmt.Sprintf("P%02d", i)}).Want(http.StatusCreated)
	}
	seen := []string{}
	for page := 1; page <= 3; page++ {
		var l data.List[map[string]any]
		c.Get(fmt.Sprintf("%s/contacts?per_page=10&page=%d&sort=first_name", A, page)).Want(http.StatusOK).JSON(&l)
		if l.Total != 25 || l.PerPage != 10 || l.Page != page {
			t.Errorf("page %d says total %d, per_page %d, page %d", page, l.Total, l.PerPage, l.Page)
		}
		for _, v := range l.Items {
			seen = append(seen, v["first_name"].(string))
		}
	}
	if len(seen) != 25 || seen[0] != "P00" || seen[24] != "P24" || !slices.IsSorted(seen) {
		t.Errorf("the pages hold %v", seen)
	}
	c.Get(A + "/contacts?sort=notes").Want(http.StatusBadRequest)
	c.Get(A + "/contacts?filter%5Bnotes%5D=x").Want(http.StatusBadRequest)
	c.Get(A + "/contacts?per_page=101").Want(http.StatusUnprocessableEntity)
	c.Get(A + "/contacts?page=zero").Want(http.StatusBadRequest)
}

// The PRD's mobile workflow: a person invited as a member (app role viewer)
// signs in on a phone, gets a full token, and works a deal from lead to won
// with it; a read token of the same person stays read-only; the membership
// counts on every request; and the token's own life (sign-out, revocation,
// expiry, the account's removal) ends it at once.
func TestV1MobileWorkflow(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	_, tok := invite(t, c, a.ID, "sam@example.com", "member")
	sam := join(t, c, tok, "sam@example.com")
	var me auth.User
	sam.Get("/api/v1/auth/me").Want(http.StatusOK).JSON(&me)
	if me.Role != "viewer" {
		t.Fatalf("an invited person has the app role %q, want viewer", me.Role)
	}
	full := newToken(t, sam, "Sam's phone", "full")
	read := newToken(t, sam, "Sam's tablet", "read")
	sam.Post("/api/v1/auth/logout", nil).Want(http.StatusNoContent)
	F, R := full.Secret, read.Secret

	var cur struct {
		Token workspaces.Token `json:"token"`
		User  struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	bearer(c, "GET", "/api/v1/tokens/current", F, 0, nil).Want(http.StatusOK).JSON(&cur)
	if cur.User.Email != "sam@example.com" || cur.Token.ID != full.ID || cur.Token.Access != "full" {
		t.Errorf("current is %+v", cur)
	}
	var ws []workspaces.View
	bearer(c, "GET", "/api/v1/workspaces", F, 0, nil).Want(http.StatusOK).JSON(&ws)
	if len(ws) != 1 || ws[0].Role != "member" {
		t.Errorf("the phone sees %+v", ws)
	}

	// The workflow, through the full token.
	var co, ct, d map[string]any
	bearer(c, "POST", "/api/v1/companies", F, a.ID, map[string]any{"name": "Northwind"}).Want(http.StatusCreated).JSON(&co)
	bearer(c, "POST", "/api/v1/contacts", F, a.ID, map[string]any{"first_name": "Nancy", "company_id": co["id"]}).Want(http.StatusCreated).JSON(&ct)
	bearer(c, "GET", "/api/v1/contacts?q=Nancy", F, a.ID, nil).Want(http.StatusOK)
	bearer(c, "POST", "/api/v1/deals", F, a.ID, map[string]any{"title": "Renewal", "amount": 80, "stage": "lead", "company_id": co["id"], "contact_id": ct["id"]}).Want(http.StatusCreated).JSON(&d)
	did := id(int64(d["id"].(float64)))
	bearer(c, "POST", "/api/v1/activities", F, a.ID, map[string]any{"kind": "meeting", "subject": "Visit", "deal_id": d["id"], "due_at": "2026-12-20T10:00:00Z"}).Want(http.StatusCreated)
	for _, stage := range []string{"qualified", "proposal", "won"} {
		bearer(c, "PATCH", "/api/v1/deals/"+did, F, a.ID, map[string]any{"stage": stage}).Want(http.StatusOK)
	}
	var s deals.PipelineStats
	bearer(c, "GET", "/api/v1/deals/stats", F, a.ID, nil).Want(http.StatusOK).JSON(&s)
	if s.WonValue != 80 || s.WonThisMonth != 1 {
		t.Errorf("stats %+v", s)
	}
	bearer(c, "DELETE", "/api/v1/deals/"+did, F, a.ID, nil).Want(http.StatusForbidden) // a member deletes nothing
	bearer(c, "GET", "/api/v1/contacts", F, 0, nil).Want(http.StatusBadRequest)        // no workspace named

	// The read token reads, and only reads.
	bearer(c, "GET", "/api/v1/deals/"+did, R, a.ID, nil).Want(http.StatusOK)
	wantMessage(t, bearer(c, "POST", "/api/v1/companies", R, a.ID, map[string]any{"name": "No"}), http.StatusForbidden, "This token reads only.")
	bearer(c, "PATCH", "/api/v1/deals/"+did, R, a.ID, map[string]any{"title": "No"}).Want(http.StatusForbidden)
	owner := newToken(t, c, "Owner's laptop", "read")
	bearer(c, "DELETE", "/api/v1/deals/"+did, owner.Secret, a.ID, nil).Want(http.StatusForbidden)

	// What a token never does: the account, its tokens, workspace changes.
	bearer(c, "GET", "/api/v1/auth/me", F, 0, nil).Want(http.StatusUnauthorized)
	wantMessage(t, bearer(c, "POST", "/api/v1/tokens", F, 0, map[string]any{"name": "more", "access": "full"}), http.StatusForbidden, "Do this signed in, not with a token.")
	bearer(c, "GET", "/api/v1/tokens", F, 0, nil).Want(http.StatusForbidden)
	bearer(c, "POST", "/api/v1/workspaces/invitation/accept", F, 0, map[string]any{"token": "x"}).Want(http.StatusForbidden)
	ownerFull := newToken(t, c, "Owner's phone", "full")
	for _, r := range []*warptest.Response{
		bearer(c, "POST", "/api/v1/workspaces/"+id(a.ID)+"/invitations", ownerFull.Secret, 0, map[string]any{"email": "x@example.com", "role": "viewer"}),
		bearer(c, "PATCH", "/api/v1/workspaces/"+id(a.ID), ownerFull.Secret, 0, map[string]any{"name": "No"}),
		bearer(c, "POST", "/api/v1/workspaces/"+id(a.ID)+"/credentials", ownerFull.Secret, 0, map[string]any{"name": "x", "actions": []string{"contacts:read"}}),
		bearer(c, "POST", "/api/v1/workspaces", ownerFull.Secret, 0, map[string]any{"name": "No"}),
	} {
		wantMessage(t, r, http.StatusForbidden, "Do this signed in, not with a token.")
	}
	bearer(c, "GET", "/api/v1/workspaces/"+id(a.ID)+"/members", ownerFull.Secret, 0, nil).Want(http.StatusOK)
	bearer(c, "GET", "/api/v1/workspaces/current", ownerFull.Secret, 0, nil).Want(http.StatusOK)
	for _, r := range []*warptest.Response{
		bearer(c, "POST", "/api/v1/workspaces/"+id(a.ID)+"/select", ownerFull.Secret, 0, nil),
		bearer(c, "GET", "/api/v1/workspaces/"+id(a.ID)+"/credentials", ownerFull.Secret, 0, nil),
		bearer(c, "GET", "/api/v1/workspaces/"+id(a.ID)+"/invitations", ownerFull.Secret, 0, nil),
	} {
		wantMessage(t, r, http.StatusForbidden, "Do this signed in, not with a token.")
	}
	// A read-only device signs itself out.
	bearer(c, "DELETE", "/api/v1/tokens/current", owner.Secret, 0, nil).Want(http.StatusNoContent)
	bearer(c, "GET", "/api/v1/tokens/current", owner.Secret, 0, nil).Want(http.StatusUnauthorized)

	// The membership counts on every request.
	c.Patch("/api/workspaces/"+id(a.ID)+"/members/"+id(me.ID), map[string]any{"role": "viewer"}).Want(http.StatusOK)
	bearer(c, "POST", "/api/v1/companies", F, a.ID, map[string]any{"name": "No"}).Want(http.StatusForbidden)
	c.Delete("/api/workspaces/" + id(a.ID) + "/members/" + id(me.ID)).Want(http.StatusNoContent)
	bearer(c, "GET", "/api/v1/companies", F, a.ID, nil).Want(http.StatusForbidden)
	bearer(c, "GET", "/w/"+id(a.ID)+"/api/v1/companies", F, 0, nil).Want(http.StatusForbidden)
	bearer(c, "GET", "/api/v1/tokens/current", F, 0, nil).Want(http.StatusOK)

	// Signing out ends the token; the session revokes another; the list
	// keeps both, without secrets.
	bearer(c, "DELETE", "/api/v1/tokens/current", F, 0, nil).Want(http.StatusNoContent)
	wantMessage(t, bearer(c, "GET", "/api/v1/tokens/current", F, 0, nil), http.StatusUnauthorized, "This token is not valid.")
	sam = signIn(c, "sam@example.com")
	sam.Delete("/api/v1/tokens/" + id(read.ID)).Want(http.StatusNoContent)
	sam.Delete("/api/v1/tokens/" + id(read.ID)).Want(http.StatusNoContent)
	c.Delete("/api/v1/tokens/" + id(full.ID)).Want(http.StatusNotFound) // another's token
	bearer(c, "GET", "/api/v1/workspaces", R, 0, nil).Want(http.StatusUnauthorized)
	r := sam.Get("/api/v1/tokens").Want(http.StatusOK)
	if strings.Contains(string(r.Body), F) || strings.Contains(string(r.Body), R) {
		t.Error("the list answers a secret")
	}
	var list []workspaces.Token
	r.JSON(&list)
	if len(list) != 2 || list[0].State != "revoked" || list[1].State != "revoked" {
		t.Errorf("Sam's tokens %+v", list)
	}

	// Expiry, and the account's removal.
	later := newToken(t, sam, "Later", "full")
	bearer(c, "GET", "/api/v1/tokens/current", later.Secret, 0, nil).Want(http.StatusOK)
	db := data.For(c.App)
	db.SetClock(func() time.Time { return time.Now().Add(91 * 24 * time.Hour) })
	bearer(c, "GET", "/api/v1/tokens/current", later.Secret, 0, nil).Want(http.StatusUnauthorized)
	db.SetClock(nil)
	if err := auth.RemoveUser(context.Background(), c.App, me.ID); err != nil {
		t.Fatal(err)
	}
	bearer(c, "GET", "/api/v1/tokens/current", later.Secret, 0, nil).Want(http.StatusUnauthorized)

	// A token's own rules.
	c.Post("/api/v1/tokens", map[string]any{"name": "", "access": "full"}).Want(http.StatusUnprocessableEntity)
	c.Post("/api/v1/tokens", map[string]any{"name": "x", "access": "admin"}).Want(http.StatusUnprocessableEntity)
	c.Post("/api/v1/tokens", map[string]any{"name": "x", "access": "full", "days": 400}).Want(http.StatusUnprocessableEntity)
	c.Fork().Post("/api/v1/tokens", map[string]any{"name": "x", "access": "full"}).Want(http.StatusUnauthorized)
	bearer(c, "GET", "/api/v1/companies", "crmu_nothing", a.ID, nil).Want(http.StatusUnauthorized)
}

// An integration credential is its workspace's: it lists what it may read,
// does what it was given and nothing more, never reaches another workspace
// or route, and ends at once when revoked.
func TestV1IntegrationCredentials(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	b := made(t, c, "Beta")
	A := in(a.ID) + "/api/v1"
	for i := range 12 {
		c.Post(A+"/contacts", map[string]any{"first_name": fmt.Sprintf("C%02d", i)}).Want(http.StatusCreated)
	}
	c.Post(in(b.ID)+"/api/v1/contacts", map[string]any{"first_name": "Beta's"}).Want(http.StatusCreated)
	var d deals.Deal
	c.Post(A+"/deals", map[string]any{"title": "Big", "stage": "lead"}).Want(http.StatusCreated).JSON(&d)

	// A read-only integration lists, and writes nothing.
	ro := newCredential(t, c, a.ID, "Reporting", "contacts:read")
	var l data.List[map[string]any]
	bearer(c, "GET", "/api/v1/contacts?per_page=5&page=3", ro.Secret, 0, nil).Want(http.StatusOK).JSON(&l)
	if l.Total != 12 || len(l.Items) != 2 {
		t.Errorf("the integration's page 3 holds %d of %d", len(l.Items), l.Total)
	}
	wantMessage(t, bearer(c, "POST", "/api/v1/contacts", ro.Secret, 0, map[string]any{"first_name": "No"}), http.StatusForbidden, "This credential cannot do that.")
	bearer(c, "GET", "/api/v1/deals", ro.Secret, 0, nil).Want(http.StatusForbidden)
	bearer(c, "GET", "/api/v1/deals/stats", ro.Secret, 0, nil).Want(http.StatusForbidden)
	bearer(c, "GET", "/api/v1/contacts", ro.Secret, b.ID, nil).Want(http.StatusForbidden)
	bearer(c, "GET", "/w/"+id(b.ID)+"/api/v1/contacts", ro.Secret, 0, nil).Want(http.StatusForbidden)
	bearer(c, "GET", "/api/v1/contacts", ro.Secret, a.ID, nil).Want(http.StatusOK)
	for _, path := range []string{"/api/v1/workspaces", "/api/v1/auth/me", "/api/v1/tokens/current", "/api/v1/workspaces/" + id(a.ID) + "/members"} {
		bearer(c, "GET", path, ro.Secret, 0, nil).Want(http.StatusUnauthorized)
	}

	// One given what it does.
	w := newCredential(t, c, a.ID, "Dialer", "deals:read", "activities:create")
	bearer(c, "POST", "/api/v1/activities", w.Secret, 0, map[string]any{"kind": "call", "subject": "Dialed", "deal_id": d.ID}).Want(http.StatusCreated)
	bearer(c, "GET", "/api/v1/deals/stats", w.Secret, 0, nil).Want(http.StatusOK)
	bearer(c, "GET", "/api/v1/activities", w.Secret, 0, nil).Want(http.StatusForbidden)
	bearer(c, "PATCH", "/api/v1/deals/"+id(d.ID), w.Secret, 0, map[string]any{"stage": "won"}).Want(http.StatusForbidden)

	// Revoked: refused at once, kept in the list with who and when.
	c.Delete("/api/v1/workspaces/" + id(a.ID) + "/credentials/" + id(ro.ID)).Want(http.StatusNoContent)
	c.Delete("/api/v1/workspaces/" + id(a.ID) + "/credentials/" + id(ro.ID)).Want(http.StatusNoContent)
	wantMessage(t, bearer(c, "GET", "/api/v1/contacts", ro.Secret, 0, nil), http.StatusUnauthorized, "This credential is not valid.")
	r := c.Get("/api/v1/workspaces/" + id(a.ID) + "/credentials").Want(http.StatusOK)
	if strings.Contains(string(r.Body), ro.Secret) || strings.Contains(string(r.Body), w.Secret) {
		t.Error("the list answers a secret")
	}
	var creds []workspaces.Credential
	r.JSON(&creds)
	if len(creds) != 2 || creds[0].ID != w.ID || creds[0].State != "active" || creds[1].State != "revoked" || creds[1].RevokedBy != "owner@example.com" || creds[1].CreatedBy != "owner@example.com" || creds[1].RevokedAt == nil {
		t.Errorf("the credentials %+v", creds)
	}
	c.Delete("/api/v1/workspaces/" + id(b.ID) + "/credentials/" + id(w.ID)).Want(http.StatusNotFound)

	// Expired.
	db := data.For(c.App)
	db.SetClock(func() time.Time { return time.Now().Add(91 * 24 * time.Hour) })
	bearer(c, "GET", "/api/v1/deals", w.Secret, 0, nil).Want(http.StatusUnauthorized)
	db.SetClock(nil)

	// Who makes them, and with what.
	member, _ := joined(t, c, a.ID, "member")
	member.Post("/api/v1/workspaces/"+id(a.ID)+"/credentials", map[string]any{"name": "x", "actions": []string{"contacts:read"}}).Want(http.StatusForbidden)
	member.Get("/api/v1/workspaces/" + id(a.ID) + "/credentials").Want(http.StatusForbidden)
	admin, _ := joined(t, c, a.ID, "administrator")
	newCredential(t, admin, a.ID, "Admin's", "companies:read")
	for _, bad := range []map[string]any{
		{"name": "x", "actions": []string{}},
		{"name": "x", "actions": []string{"contacts:read", "contacts:read"}},
		{"name": "x", "actions": []string{"users:read"}},
		{"name": "x", "actions": []string{"contacts:write"}},
		{"name": "", "actions": []string{"contacts:read"}},
		{"name": "x", "actions": []string{"contacts:read"}, "days": 366},
	} {
		c.Post("/api/v1/workspaces/"+id(a.ID)+"/credentials", bad).Want(http.StatusUnprocessableEntity)
	}
	bearer(c, "GET", "/api/v1/contacts", "crmi_nothing", 0, nil).Want(http.StatusUnauthorized)
}

// An integration's stream carries the changes of the resources it may read
// alone, and ends when it is revoked; a user token's ends when it does.
func TestV1LiveForIntegrationsAndTokens(t *testing.T) {
	defer workspaces.SetHeartbeat(100 * time.Millisecond)()
	c := start(t)
	a := owned(t, c)
	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()
	cr := newCredential(t, c, a.ID, "Deal feed", "deals:read")
	tok := newToken(t, c, "Owner's phone", "read")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	open := func(token, query string) *stream {
		r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/workspaces/live"+query, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(r)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("open: %v %v", err, res)
		}
		s := &stream{t: t, lines: make(chan string, 64), done: make(chan struct{})}
		go func() {
			defer res.Body.Close()
			defer close(s.done)
			sc := bufio.NewScanner(res.Body)
			for sc.Scan() {
				if l := sc.Text(); strings.HasPrefix(l, "data: {\"workspace_id\"") || l == "event: ready" {
					s.lines <- l
				}
			}
		}()
		if l := s.next(); l != "event: ready" {
			t.Fatalf("began with %q", l)
		}
		return s
	}
	feed := open(cr.Secret, "")
	phone := open(tok.Secret, "?workspace="+id(a.ID))

	var ctc, d map[string]any
	c.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated)
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann"}).Want(http.StatusCreated).JSON(&ctc)
	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "Big", "stage": "lead"}).Want(http.StatusCreated).JSON(&d)
	if l := feed.next(); l != change(a.ID, "deals", "created", int64(d["id"].(float64))) {
		t.Errorf("the deal feed's first change is %s, want the deal's alone", l)
	}
	feed.none()
	for range 3 {
		phone.next()
	}

	b := made(t, c, "Beta")
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/workspaces/live?workspace="+id(b.ID), nil)
	r.Header.Set("Authorization", "Bearer "+cr.Secret)
	if res, err := http.DefaultClient.Do(r); err != nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("the feed on another workspace: %v %v", err, res)
	}

	c.Delete("/api/v1/workspaces/" + id(a.ID) + "/credentials/" + id(cr.ID)).Want(http.StatusNoContent)
	c.Delete("/api/v1/tokens/" + id(tok.ID)).Want(http.StatusNoContent)
	for name, s := range map[string]*stream{"the revoked feed": feed, "the revoked phone": phone} {
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
			t.Errorf("%s's stream stayed open", name)
		}
	}
}

// The examples of docs/examples run as written, with curl, against a server.
func TestV1ExamplesRun(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl is not installed")
	}
	defer workspaces.SetHeartbeat(200 * time.Millisecond)()
	c := start(t)
	a := owned(t, c)
	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()
	_, tok := invite(t, c, a.ID, "sam@example.com", "member")
	join(t, c, tok, "sam@example.com")
	for i := range 3 {
		c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": fmt.Sprintf("Ex%d", i), "last_name": "Ample"}).Want(http.StatusCreated)
	}
	var d deals.Deal
	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "Example", "stage": "lead"}).Want(http.StatusCreated).JSON(&d)
	dir, _ := filepath.Abs("../../docs/examples")
	run := func(name string, env ...string) string {
		t.Helper()
		cmd := exec.Command("bash", filepath.Join(dir, name))
		cmd.Env = append(os.Environ(), append([]string{"CRM_URL=" + srv.URL}, env...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s failed: %v\n%s", name, err, out)
		}
		return string(out)
	}

	// A password with a quote, a backslash and a space signs in as typed.
	const odd = `say "hi" \ then go`
	signIn(c, "sam@example.com").Post("/api/auth/password/change", map[string]any{"current": authtest.Password, "password": odd}).Want(http.StatusNoContent)
	out := run("mobile-sign-in.sh", "CRM_EMAIL=sam@example.com", "CRM_PASSWORD="+odd, "CRM_WORKSPACE="+id(a.ID))
	token, rest, _ := strings.Cut(out, "\n")
	if !strings.HasPrefix(token, "crmu_") || !strings.Contains(rest, `"total":3`) {
		t.Errorf("mobile-sign-in.sh printed %q", out)
	}

	cr := newCredential(t, c, a.ID, "Examples", "contacts:read", "deals:read")
	out = run("list-contacts.sh", "CRM_TOKEN="+cr.Secret, "PER_PAGE=2")
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 3 || !strings.HasSuffix(lines[2], "Ex2 Ample") {
		t.Errorf("list-contacts.sh printed %q", out)
	}

	out = run("create-activity.sh", "CRM_TOKEN="+token, "CRM_WORKSPACE="+id(a.ID), "DEAL_ID="+id(d.ID), "DUE_AT=2026-12-24T09:00:00Z")
	if !strings.Contains(out, `"kind":"meeting"`) || !strings.Contains(out, `"due_at":"2026-12-24T09:00:00Z"`) {
		t.Errorf("create-activity.sh printed %q", out)
	}

	// subscribe-deals.sh, until its credential is revoked.
	cmd := exec.Command("bash", filepath.Join(dir, "subscribe-deals.sh"))
	cmd.Env = append(os.Environ(), "CRM_URL="+srv.URL, "CRM_TOKEN="+cr.Secret, "ONCE=1")
	var buf lockedBuffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(buf.String(), "ready") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	c.Patch(in(a.ID)+"/api/deals/"+id(d.ID), map[string]any{"stage": "won"}).Want(http.StatusOK)
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Not a deal"}).Want(http.StatusCreated)
	deadline = time.Now().Add(5 * time.Second)
	for !strings.Contains(buf.String(), "updated") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	c.Delete("/api/v1/workspaces/" + id(a.ID) + "/credentials/" + id(cr.ID)).Want(http.StatusNoContent)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("subscribe-deals.sh did not end after its credential was revoked: %q", buf.String())
	}
	if got := strings.TrimSpace(buf.String()); got != "ready\nupdated "+id(d.ID) {
		t.Errorf("subscribe-deals.sh printed %q", got)
	}
}

// lockedBuffer is a buffer a command writes while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// A Warp API key (API_KEYS=on) is not a session: it acts as its person, its
// role capped, but every session-only route refuses it as it refuses a user
// token, and it cannot make a user token or a credential to escape its cap.
func TestV1WarpKeysAreNotSessions(t *testing.T) {
	c := warptest.New(t, map[string]string{
		"DB_DRIVER":        "sqlite",
		"DB_URL":           "file:" + filepath.Join(t.TempDir(), "data", "test.db"),
		"AUTH_SECRET":      "a secret for tests that is long enough to sign",
		"AUTH_OWNER_EMAIL": "owner@example.com",
		"API_KEYS":         "on",
	}, app.Modules()...)
	a := owned(t, c)
	var key struct {
		Secret string `json:"secret"`
	}
	c.Post("/api/auth/keys", map[string]any{"name": "Script", "role": "owner"}).Want(http.StatusCreated).JSON(&key)
	if key.Secret == "" {
		t.Fatal("no key was made")
	}
	ws := "/api/v1/workspaces/" + id(a.ID)
	bearer(c, "GET", "/api/v1/workspaces", key.Secret, 0, nil).Want(http.StatusOK)
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/v1/tokens", nil},
		{"POST", "/api/v1/tokens", map[string]any{"name": "Escape", "access": "full"}},
		{"DELETE", "/api/v1/tokens/1", nil},
		{"POST", "/api/v1/workspaces", map[string]any{"name": "Another"}},
		{"POST", ws + "/select", nil},
		{"PATCH", ws, map[string]any{"name": "Renamed"}},
		{"POST", ws + "/members", map[string]any{"email": "x@example.com", "role": "viewer"}},
		{"GET", ws + "/invitations", nil},
		{"POST", ws + "/invitations", map[string]any{"email": "x@example.com", "role": "viewer"}},
		{"GET", ws + "/credentials", nil},
		{"POST", ws + "/credentials", map[string]any{"name": "Escape", "actions": []string{"deals:read"}}},
		{"DELETE", ws + "/credentials/1", nil},
		{"POST", ws + "/transfer", map[string]any{"user_id": 1}},
	} {
		got := bearer(c, r.method, r.path, key.Secret, 0, r.body)
		if got.Status != http.StatusForbidden {
			t.Errorf("%s %s with a Warp key answered %d, wanted 403: %s", r.method, r.path, got.Status, got.Body)
			continue
		}
		wantMessage(t, got, http.StatusForbidden, "Do this signed in, not with a token.")
	}
	// A key is the request's identity even beside the owner's session cookie.
	both := httptest.NewRequest("POST", "http://warptest.local/api/v1/tokens", strings.NewReader(`{"name":"Escape","access":"full"}`))
	both.Header.Set("Origin", "http://warptest.local")
	both.Header.Set("Content-Type", "application/json")
	both.Header.Set("Authorization", "Bearer "+key.Secret)
	wantMessage(t, c.Do(both), http.StatusForbidden, "Do this signed in, not with a token.")
	c.Get("/api/v1/tokens").Want(http.StatusOK)
}

// tokens lists every token of its person, not only the newest page.
func TestV1TokenListIsWhole(t *testing.T) {
	c := start(t)
	owned(t, c)
	first := newToken(t, c, "Oldest phone", "read")
	for i := range 104 {
		newToken(t, c, fmt.Sprintf("Phone %d", i), "full")
	}
	var list []workspaces.Token
	c.Get("/api/v1/tokens").Want(http.StatusOK).JSON(&list)
	if len(list) != 105 {
		t.Fatalf("tokens listed %d of 105", len(list))
	}
	if list[0].Name != "Phone 103" || list[104].ID != first.ID {
		t.Errorf("tokens are not newest first down to the oldest: first %q, last id %d", list[0].Name, list[104].ID)
	}
}

// A Warp key acts with the lower of its role and its person's workspace role
// on each action: a viewer key of a workspace's administrator reads, and
// every create, update and delete through it is 403, while the owner's owner
// key does all four.
func TestV1WarpKeyRoleCapsTheAction(t *testing.T) {
	c := warptest.New(t, map[string]string{
		"DB_DRIVER":        "sqlite",
		"DB_URL":           "file:" + filepath.Join(t.TempDir(), "data", "test.db"),
		"AUTH_SECRET":      "a secret for tests that is long enough to sign",
		"AUTH_OWNER_EMAIL": "owner@example.com",
		"API_KEYS":         "on",
	}, app.Modules()...)
	a := owned(t, c)
	key := func(c *warptest.Client, role string) string {
		t.Helper()
		var k struct {
			Secret string `json:"secret"`
		}
		c.Post("/api/auth/keys", map[string]any{"name": "Script " + role, "role": role}).Want(http.StatusCreated).JSON(&k)
		return k.Secret
	}
	var ct struct {
		ID int64 `json:"id"`
	}
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Kept"}).Want(http.StatusCreated).JSON(&ct)
	contact := "/api/v1/contacts/" + id(ct.ID)

	admin, _ := joined(t, c, a.ID, "administrator")
	viewerKey := key(admin, "viewer")
	bearer(c, "GET", "/api/v1/contacts", viewerKey, a.ID, nil).Want(http.StatusOK)
	bearer(c, "GET", contact, viewerKey, a.ID, nil).Want(http.StatusOK)
	bearer(c, "GET", "/api/v1/deals/stats", viewerKey, a.ID, nil).Want(http.StatusOK)
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/v1/contacts", map[string]any{"first_name": "Not made"}},
		{"PATCH", contact, map[string]any{"first_name": "Not changed"}},
		{"DELETE", contact, nil},
	} {
		wantMessage(t, bearer(c, r.method, r.path, viewerKey, a.ID, r.body), http.StatusForbidden, "This key's role does not allow this.")
	}

	ownerKey := key(c, "owner")
	var made struct {
		ID int64 `json:"id"`
	}
	bearer(c, "POST", "/api/v1/contacts", ownerKey, a.ID, map[string]any{"first_name": "Made"}).Want(http.StatusCreated).JSON(&made)
	bearer(c, "PATCH", "/api/v1/contacts/"+id(made.ID), ownerKey, a.ID, map[string]any{"first_name": "Changed"}).Want(http.StatusOK)
	bearer(c, "DELETE", "/api/v1/contacts/"+id(made.ID), ownerKey, a.ID, nil).Want(http.StatusNoContent)
	bearer(c, "GET", contact, ownerKey, a.ID, nil).Want(http.StatusOK)
}
