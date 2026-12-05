package workspaces_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/auth/authtest"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/warptest"

	"crm/app"
	"crm/app/companies"
	"crm/app/deals"
	"crm/app/workspaces"

	_ "modernc.org/sqlite"
)

// start starts the app's modules over a database file of the test's own.
func start(t *testing.T) *warptest.Client {
	t.Helper()
	return startOn(t, filepath.Join(t.TempDir(), "data", "test.db"))
}

// startOn starts the app over the database file at path: a second start on
// the same file is the app started again, after an upgrade or a restart.
func startOn(t *testing.T, path string) *warptest.Client {
	t.Helper()
	return warptest.New(t, map[string]string{
		"DB_DRIVER":        "sqlite",
		"DB_URL":           "file:" + path,
		"AUTH_SECRET":      "a secret for tests that is long enough to sign",
		"AUTH_OWNER_EMAIL": "owner@example.com",
	}, app.Modules()...)
}

// mine lists the workspaces the client's account belongs to.
func mine(c *warptest.Client) []workspaces.View {
	var l []workspaces.View
	c.Get("/api/workspaces").Want(http.StatusOK).JSON(&l)
	return l
}

// in is the prefix that names workspace id in front of /api.
func in(id int64) string { return "/w/" + strconv.FormatInt(id, 10) }

// owned signs the owner in on a new install and returns the one workspace
// the owner has, Main.
func owned(t *testing.T, c *warptest.Client) workspaces.View {
	t.Helper()
	authtest.Owner(t, c)
	l := mine(c)
	if len(l) != 1 || l[0].Name != "Main" || l[0].Role != "owner" {
		t.Fatalf("on a new install the owner has %+v, want only Main, as owner", l)
	}
	return l[0]
}

// made makes a workspace as c's account.
func made(t *testing.T, c *warptest.Client, name string) workspaces.View {
	t.Helper()
	var v workspaces.View
	c.Post("/api/workspaces", map[string]any{"name": name}).Want(http.StatusCreated).JSON(&v)
	return v
}

// joined makes an account and adds it to workspace ws with role, as the
// owner c; it returns the account's client and the account.
func joined(t *testing.T, c *warptest.Client, ws int64, role string) (*warptest.Client, auth.User) {
	t.Helper()
	f, u := authtest.As(t, c, "viewer")
	c.Post("/api/workspaces/"+strconv.FormatInt(ws, 10)+"/members", map[string]any{"email": u.Email, "role": role}).Want(http.StatusCreated)
	return f, u
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

// Two workspaces never meet: each lists, shows, changes, removes, picks and
// adds up its own records alone, a record of the other is a 404 in the words
// of one that does not exist, and a relation to the other's is a 422.
func TestTwoWorkspacesDoNotMeet(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	b := made(t, c, "Beta")

	var inA, inB companies.Company
	c.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated).JSON(&inA)
	c.Post(in(b.ID)+"/api/companies", map[string]any{"name": "Bolt"}).Want(http.StatusCreated).JSON(&inB)
	if inA.WorkspaceID != a.ID || inB.WorkspaceID != b.ID {
		t.Fatalf("made in %d and %d, want %d and %d", inA.WorkspaceID, inB.WorkspaceID, a.ID, b.ID)
	}

	var l data.List[companies.Company]
	c.Get(in(a.ID) + "/api/companies?filter%5Bworkspace_id%5D=" + id(b.ID)).Want(http.StatusOK).JSON(&l)
	if l.Total != 1 || l.Items[0].ID != inA.ID {
		t.Errorf("A lists %+v, want only Acme", l.Items)
	}
	var refs []data.Ref
	c.Get(in(b.ID) + "/api/companies/all").Want(http.StatusOK).JSON(&refs)
	if len(refs) != 1 || refs[0].ID != inB.ID {
		t.Errorf("B's all is %+v, want only Bolt", refs)
	}
	c.Get(in(a.ID) + "/api/companies?q=Bolt").Want(http.StatusOK).JSON(&l)
	if l.Total != 0 {
		t.Errorf("searching A for Bolt finds %+v", l.Items)
	}

	missing := c.Get(in(a.ID) + "/api/companies/999999").Want(http.StatusNotFound).Error()
	for name, r := range map[string]*warptest.Response{
		"show":   c.Get(in(a.ID) + "/api/companies/" + id(inB.ID)),
		"update": c.Patch(in(a.ID)+"/api/companies/"+id(inB.ID), map[string]any{"name": "Stolen"}),
		"remove": c.Delete(in(a.ID) + "/api/companies/" + id(inB.ID)),
	} {
		r.Want(http.StatusNotFound)
		if got, want := r.Error().Message, strings.Replace(missing.Message, "999999", id(inB.ID), 1); got != want {
			t.Errorf("%s of B's company from A says %q, want %q", name, got, want)
		}
	}
	var still companies.Company
	c.Get(in(b.ID) + "/api/companies/" + id(inB.ID)).Want(http.StatusOK).JSON(&still)
	if still.Name != "Bolt" {
		t.Errorf("B's company is %+v after A's tries", still)
	}

	// A relation to the other workspace's record is refused on its field.
	e := c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann", "company_id": inB.ID}).Want(http.StatusUnprocessableEntity).Error()
	if e.Fields["company_id"] != "No company has id "+id(inB.ID)+"." {
		t.Errorf("a contact of A on B's company: %+v", e)
	}
	var ann map[string]any
	c.Post(in(a.ID)+"/api/contacts", map[string]any{"first_name": "Ann", "company_id": inA.ID}).Want(http.StatusCreated).JSON(&ann)
	annID := int64(ann["id"].(float64))
	c.Patch(in(a.ID)+"/api/contacts/"+id(annID), map[string]any{"company_id": inB.ID}).Want(http.StatusUnprocessableEntity)
	var bob map[string]any
	c.Post(in(b.ID)+"/api/contacts", map[string]any{"first_name": "Bob"}).Want(http.StatusCreated).JSON(&bob)
	bobID := int64(bob["id"].(float64))
	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "x", "stage": "lead", "contact_id": bobID}).Want(http.StatusUnprocessableEntity)
	var dealB deals.Deal
	c.Post(in(b.ID)+"/api/deals", map[string]any{"title": "Big", "amount": 500, "stage": "won", "company_id": inB.ID}).Want(http.StatusCreated).JSON(&dealB)
	c.Post(in(a.ID)+"/api/activities", map[string]any{"kind": "note", "subject": "x", "deal_id": dealB.ID}).Want(http.StatusUnprocessableEntity)

	// Stats add up the request's workspace.
	c.Post(in(a.ID)+"/api/deals", map[string]any{"title": "Small", "amount": 7, "stage": "lead"}).Want(http.StatusCreated)
	var sa, sb deals.PipelineStats
	c.Get(in(a.ID) + "/api/deals/stats").Want(http.StatusOK).JSON(&sa)
	c.Get(in(b.ID) + "/api/deals/stats").Want(http.StatusOK).JSON(&sb)
	if sa.Deals != 1 || sa.OpenValue != 7 || sa.WonValue != 0 || sb.Deals != 1 || sb.WonValue != 500 || sb.WonThisMonth != 1 {
		t.Errorf("stats A %+v, B %+v", sa, sb)
	}
}

// A request names its workspace, by the prefix or the header; with none it
// is a 400, and with one the account is not a member of, or that does not
// exist, a 403.
func TestARequestNamesItsWorkspace(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	other, _ := authtest.As(t, c, "administrator")
	b := made(t, other, "Theirs")

	c.Get("/api/companies").Want(http.StatusBadRequest)
	c.Get("/api/deals/stats").Want(http.StatusBadRequest)
	c.Post("/api/companies", map[string]any{"name": "Nowhere"}).Want(http.StatusBadRequest)
	if e := c.Get(in(b.ID) + "/api/companies").Want(http.StatusForbidden).Error(); e.Message != "Choose a workspace you belong to." {
		t.Errorf("a workspace not mine says %q", e.Message)
	}
	c.Get(in(999999) + "/api/companies").Want(http.StatusForbidden)
	c.Get(in(a.ID) + "/api/companies").Want(http.StatusOK)

	header := func(path, ws string) *warptest.Response {
		r := httptest.NewRequest(http.MethodGet, "http://warptest.local"+path, nil)
		r.Header.Set("Origin", "http://warptest.local")
		r.Header.Set("X-Workspace", ws)
		return c.Do(r)
	}
	header("/api/companies", id(a.ID)).Want(http.StatusOK)
	header("/api/companies", id(b.ID)).Want(http.StatusForbidden)
	header("/api/companies", "seven").Want(http.StatusBadRequest)
	header(in(a.ID)+"/api/companies", id(b.ID)).Want(http.StatusBadRequest)

	// No session is still a 401, workspace or not.
	c.Fork().Get(in(a.ID) + "/api/companies").Want(http.StatusUnauthorized)
}

// Two tabs of one account on two workspaces: each acts where it says, and a
// create sent before the other tab switched lands where it was sent.
func TestTwoTabs(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	b := made(t, c, "Beta")

	var cur workspaces.View
	c.Get("/api/workspaces/current").Want(http.StatusOK).JSON(&cur)
	if cur.ID != a.ID {
		t.Errorf("a new tab opens on %d, want %d", cur.ID, a.ID)
	}
	c.Post("/api/workspaces/"+id(b.ID)+"/select", nil).Want(http.StatusOK)
	c.Get("/api/workspaces/current").Want(http.StatusOK).JSON(&cur)
	if cur.ID != b.ID {
		t.Errorf("after selecting B a new tab opens on %d", cur.ID)
	}

	// The first tab still shows A: its delayed create lands in A.
	var late companies.Company
	c.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Late"}).Want(http.StatusCreated).JSON(&late)
	if late.WorkspaceID != a.ID {
		t.Errorf("the delayed create landed in %d, want %d", late.WorkspaceID, a.ID)
	}
	var lb data.List[companies.Company]
	c.Get(in(b.ID) + "/api/companies").Want(http.StatusOK).JSON(&lb)
	if lb.Total != 0 {
		t.Errorf("B shows %+v", lb.Items)
	}
	for _, v := range mine(c) {
		if v.Current != (v.ID == b.ID) {
			t.Errorf("list says %+v", v)
		}
	}

	// Removed from the selected workspace, the account opens on another.
	o2, u2 := joined(t, c, b.ID, "member")
	o2.Post("/api/workspaces/"+id(b.ID)+"/select", nil).Want(http.StatusOK)
	c.Delete("/api/workspaces/" + id(b.ID) + "/members/" + id(u2.ID)).Want(http.StatusNoContent)
	o2.Get("/api/workspaces/current").Want(http.StatusForbidden)
	o2.Post("/api/workspaces/"+id(a.ID)+"/select", nil).Want(http.StatusForbidden)
}

// A role in a workspace decides what its member may do there, whatever the
// account's role in the app.
func TestRolesInAWorkspace(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	var co companies.Company
	c.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated).JSON(&co)
	one := in(a.ID) + "/api/companies/" + id(co.ID)

	viewer, _ := joined(t, c, a.ID, "viewer")
	viewer.Get(one).Want(http.StatusOK)
	viewer.Get(in(a.ID) + "/api/deals/stats").Want(http.StatusOK)
	viewer.Post(in(a.ID)+"/api/companies", map[string]any{"name": "No"}).Want(http.StatusForbidden)
	viewer.Patch(one, map[string]any{"name": "No"}).Want(http.StatusForbidden)

	member, _ := joined(t, c, a.ID, "member")
	member.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Yes"}).Want(http.StatusCreated)
	member.Patch(one, map[string]any{"name": "Acme Ltd"}).Want(http.StatusOK)
	member.Delete(one).Want(http.StatusForbidden)
	member.Patch("/api/workspaces/"+id(a.ID), map[string]any{"name": "Mine"}).Want(http.StatusForbidden)

	admin, _ := joined(t, c, a.ID, "administrator")
	admin.Patch("/api/workspaces/"+id(a.ID), map[string]any{"name": "Head office"}).Want(http.StatusOK)
	admin.Delete(one).Want(http.StatusNoContent)

	// An app-wide administrator who is not a member reads nothing.
	outsider, _ := authtest.As(t, c, "administrator")
	outsider.Get(in(a.ID) + "/api/companies").Want(http.StatusForbidden)
	outsider.Get("/api/workspaces/" + id(a.ID) + "/members").Want(http.StatusForbidden)
	if l := mine(outsider); len(l) != 0 {
		t.Errorf("an outsider lists %+v", l)
	}

	var ms []workspaces.Member
	viewer.Get("/api/workspaces/" + id(a.ID) + "/members").Want(http.StatusOK).JSON(&ms)
	if len(ms) != 4 {
		t.Errorf("members are %+v, want 4", ms)
	}
}

// Only a workspace's owners appoint, demote or remove its administrators and
// owners; an administrator manages viewers and members alone.
func TestOnlyOwnersAppointAdministrators(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	ws := "/api/workspaces/" + id(a.ID) + "/members"
	admin, adminUser := joined(t, c, a.ID, "administrator")

	_, existing := authtest.As(t, c, "viewer")
	if e := admin.Post(ws, map[string]any{"email": existing.Email, "role": "administrator"}).Want(http.StatusForbidden).Error(); e.Message != "Only an owner appoints administrators and owners." {
		t.Errorf("an administrator appointing one says %q", e.Message)
	}
	admin.Post(ws, map[string]any{"email": existing.Email, "role": "owner"}).Want(http.StatusForbidden)
	var m workspaces.Member
	admin.Post(ws, map[string]any{"email": existing.Email, "role": "member"}).Want(http.StatusCreated).JSON(&m)
	if m.UserID != existing.ID || m.Role != "member" {
		t.Errorf("added %+v", m)
	}
	admin.Post(ws, map[string]any{"email": existing.Email, "role": "viewer"}).Want(http.StatusConflict)
	admin.Patch(ws+"/"+id(existing.ID), map[string]any{"role": "administrator"}).Want(http.StatusForbidden)
	admin.Patch(ws+"/"+id(existing.ID), map[string]any{"role": "viewer"}).Want(http.StatusOK)

	// The owner promotes, and adds an existing account as administrator.
	c.Patch(ws+"/"+id(existing.ID), map[string]any{"role": "administrator"}).Want(http.StatusOK).JSON(&m)
	if m.Role != "administrator" {
		t.Errorf("promoted to %+v", m)
	}
	_, another := authtest.As(t, c, "viewer")
	c.Post(ws, map[string]any{"email": another.Email, "role": "administrator"}).Want(http.StatusCreated)

	// An administrator neither demotes nor removes another, nor an owner.
	admin.Patch(ws+"/"+id(existing.ID), map[string]any{"role": "member"}).Want(http.StatusForbidden)
	admin.Delete(ws + "/" + id(existing.ID)).Want(http.StatusForbidden)
	var me auth.User
	c.Get("/api/auth/me").Want(http.StatusOK).JSON(&me)
	admin.Delete(ws + "/" + id(me.ID)).Want(http.StatusForbidden)

	// No one changes or removes themselves, and the last owner stays.
	admin.Patch(ws+"/"+id(adminUser.ID), map[string]any{"role": "viewer"}).Want(http.StatusConflict)
	c.Patch(ws+"/"+id(me.ID), map[string]any{"role": "administrator"}).Want(http.StatusConflict)
	c.Delete(ws + "/" + id(me.ID)).Want(http.StatusConflict)
	c.Patch(ws+"/"+id(existing.ID), map[string]any{"role": "owner"}).Want(http.StatusOK)
	c.Delete(ws + "/" + id(existing.ID)).Want(http.StatusNoContent)

	// An address with no account is asked to be invited.
	if e := c.Post(ws, map[string]any{"email": "nobody@example.com", "role": "member"}).Want(http.StatusUnprocessableEntity).Error(); e.Fields["email"] != "This address has no account yet; invite it first." {
		t.Errorf("an unknown address says %+v", e)
	}
	c.Post(ws, map[string]any{"email": another.Email, "role": "boss"}).Want(http.StatusUnprocessableEntity)
}

// An app-wide owner or administrator makes workspaces, and owns each one
// made; another account makes none.
func TestWhoMakesWorkspaces(t *testing.T) {
	c := start(t)
	owned(t, c)
	member, _ := authtest.As(t, c, "member")
	member.Post("/api/workspaces", map[string]any{"name": "Mine"}).Want(http.StatusForbidden)
	admin, _ := authtest.As(t, c, "administrator")
	v := made(t, admin, "Theirs")
	if v.Role != "owner" {
		t.Errorf("the maker is %q of it", v.Role)
	}
	admin.Post("/api/workspaces", map[string]any{"name": ""}).Want(http.StatusUnprocessableEntity)
	if l := mine(c); len(l) != 1 {
		t.Errorf("the app's owner sees %+v, want only Main", l)
	}
}

// legacy writes, over the file at path, what a CRM from before workspaces
// keeps: three accounts, records with no workspace, and no workspace.
func legacy(t *testing.T, path string) (company, contact, deal int64) {
	t.Helper()
	c := startOn(t, path)
	authtest.Owner(t, c)
	authtest.As(t, c, "member")
	authtest.As(t, c, "viewer")
	db := data.For(c.App)
	ctx := t.Context()
	at := db.Now().Format("2006-01-02T15:04:05.000000000Z")
	ins := func(q string, args ...any) int64 {
		res, err := db.Exec(ctx, q, args...)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := res.LastInsertId()
		return n
	}
	for _, q := range []string{"DELETE FROM memberships", "DELETE FROM workspace_choices", "DELETE FROM workspaces", "DELETE FROM crm_migrations"} {
		ins(q)
	}
	ins(`INSERT INTO companies (id, name, created_at, updated_at) VALUES (40, 'Old Co', ?, ?)`, at, at)
	company = 40
	contact = ins(`INSERT INTO contacts (first_name, company_id, created_at, updated_at) VALUES ('Old', 40, ?, ?)`, at, at)
	deal = ins(`INSERT INTO deals (title, amount, stage, company_id, contact_id, notes, seen_stage, created_at, updated_at) VALUES ('Old deal', 250, 'proposal', 40, ?, '', '', ?, ?)`, contact, at, at)
	ins(`INSERT INTO activities (kind, subject, deal_id, created_at, updated_at) VALUES ('call', 'Old call', ?, ?, ?)`, deal, at, at)
	return company, contact, deal
}

// signIn signs a fork of c in as email.
func signIn(c *warptest.Client, email string) *warptest.Client {
	f := c.Fork()
	f.Post("/api/auth/login", map[string]string{"email": email, "password": authtest.Password}).Want(http.StatusOK)
	return f
}

// The upgrade keeps every record, id and relation, in Main, gives every
// account then a membership with its app role, and runs once: a restart after
// a member is removed or an account is made grants Main to neither.
func TestUpgradeIsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "test.db")
	company, contact, deal := legacy(t, path)

	c := startOn(t, path)
	owner := signIn(c, "owner@example.com")
	l := mine(owner)
	if len(l) != 1 || l[0].Name != "Main" || l[0].Role != "owner" {
		t.Fatalf("after the upgrade the owner has %+v", l)
	}
	main := l[0].ID
	var ms []workspaces.Member
	owner.Get("/api/workspaces/" + id(main) + "/members").Want(http.StatusOK).JSON(&ms)
	roles := []string{}
	for _, m := range ms {
		roles = append(roles, m.Email+"="+m.Role)
	}
	slices.Sort(roles)
	if want := []string{"member-1@example.com=member", "owner@example.com=owner", "viewer-2@example.com=viewer"}; !slices.Equal(roles, want) {
		t.Errorf("Main's members are %v, want %v", roles, want)
	}
	var d deals.Deal
	owner.Get(in(main) + "/api/deals/" + id(deal)).Want(http.StatusOK).JSON(&d)
	if d.WorkspaceID != main || d.CompanyID == nil || *d.CompanyID != company || d.ContactID == nil || *d.ContactID != contact {
		t.Errorf("the old deal is %+v", d)
	}
	var s deals.PipelineStats
	owner.Get(in(main) + "/api/deals/stats").Want(http.StatusOK).JSON(&s)
	if s.Deals != 1 || s.OpenValue != 250 {
		t.Errorf("stats after the upgrade %+v", s)
	}
	counts := func(c *warptest.Client) string {
		out := []string{}
		for _, r := range []string{"companies", "contacts", "deals", "activities"} {
			var l data.List[map[string]any]
			c.Get(in(main) + "/api/" + r).Want(http.StatusOK).JSON(&l)
			out = append(out, fmt.Sprintf("%s=%d", r, l.Total))
		}
		return strings.Join(out, " ")
	}
	if got := counts(owner); got != "companies=1 contacts=1 deals=1 activities=1" {
		t.Errorf("after the upgrade %s", got)
	}

	// Remove the viewer, make an account, restart.
	var viewerID int64
	for _, m := range ms {
		if m.Role == "viewer" {
			viewerID = m.UserID
		}
	}
	owner.Delete("/api/workspaces/" + id(main) + "/members/" + id(viewerID)).Want(http.StatusNoContent)
	if _, err := auth.AddUser(context.Background(), c.App, "late@example.com", authtest.Password, "administrator"); err != nil {
		t.Fatal(err)
	}

	again := startOn(t, path)
	owner = signIn(again, "owner@example.com")
	if l := mine(owner); len(l) != 1 || l[0].ID != main {
		t.Errorf("after a restart the owner has %+v", l)
	}
	if got := counts(owner); got != "companies=1 contacts=1 deals=1 activities=1" {
		t.Errorf("after a restart %s", got)
	}
	for _, email := range []string{"viewer-2@example.com", "late@example.com"} {
		if l := mine(signIn(again, email)); len(l) != 0 {
			t.Errorf("after a restart %s has %+v", email, l)
		}
	}
}

// liveClient is a real HTTP client signed in to srv as email, for a stream
// warptest's client cannot read while it is open.
func liveClient(t *testing.T, srv *httptest.Server, email string) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar}
	r, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/auth/login", strings.NewReader(`{"email":"`+email+`","password":"`+authtest.Password+`"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", srv.URL)
	res, err := hc.Do(r)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("login as %s: %v %v", email, err, res)
	}
	res.Body.Close()
	return hc
}

// A workspace's live stream carries its changes alone, to its members alone;
// the app-wide topics of the four resources are gone.
func TestLiveStreamsOneWorkspace(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	b := made(t, c, "Beta")
	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()

	c.Get("/api/live?topic=deals").Want(http.StatusNotFound)
	c.Get("/api/live?topic=companies").Want(http.StatusNotFound)

	_, u := authtest.As(t, c, "administrator")
	oc := liveClient(t, srv, u.Email)
	res, err := oc.Get(srv.URL + "/api/workspaces/live?workspace=" + id(a.ID))
	if err != nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("an outsider's stream of A: %v %v", err, res)
	}
	res.Body.Close()

	hc := liveClient(t, srv, "owner@example.com")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/workspaces/live?workspace="+id(a.ID), nil)
	res, err = hc.Do(r)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the owner's stream of A: %v %v", err, res)
	}
	defer res.Body.Close()
	lines := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	next := func(prefix string) string {
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("the stream ended waiting for %q", prefix)
				}
				if strings.HasPrefix(l, prefix) {
					return l
				}
			case <-ctx.Done():
				t.Fatalf("no %q in time", prefix)
			}
		}
	}
	next("event: ready")

	var inB, inA companies.Company
	c.Post(in(b.ID)+"/api/companies", map[string]any{"name": "Bolt"}).Want(http.StatusCreated).JSON(&inB)
	c.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated).JSON(&inA)
	next("event: change")
	got := next("data: ")
	want := fmt.Sprintf(`data: {"workspace_id":%d,"resource":"companies","action":"created","id":%d}`, a.ID, inA.ID)
	if got != want {
		t.Errorf("the first change on A's stream is %s, want %s (B's change must not come)", got, want)
	}
	c.Delete(in(a.ID) + "/api/companies/" + id(inA.ID)).Want(http.StatusNoContent)
	next("event: change")
	if got := next("data: "); got != fmt.Sprintf(`data: {"workspace_id":%d,"resource":"companies","action":"deleted","id":%d}`, a.ID, inA.ID) {
		t.Errorf("the delete on A's stream is %s", got)
	}
}

// A member removed while its stream is open is out at the next heartbeat:
// the stream ends.
func TestLiveEndsForARemovedMember(t *testing.T) {
	defer workspaces.SetHeartbeat(50 * time.Millisecond)()
	c := start(t)
	a := owned(t, c)
	_, u := joined(t, c, a.ID, "viewer")
	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()

	hc := liveClient(t, srv, u.Email)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/workspaces/live?workspace="+id(a.ID), nil)
	res, err := hc.Do(r)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the viewer's stream: %v %v", err, res)
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	if !sc.Scan() {
		t.Fatal("the stream sent nothing")
	}
	c.Delete("/api/workspaces/" + id(a.ID) + "/members/" + id(u.ID)).Want(http.StatusNoContent)
	for sc.Scan() {
	}
	if ctx.Err() != nil {
		t.Fatal("the removed member's stream was still open after 10 seconds")
	}
}

// A prefixed request is a member's: /w/<id>/api/auth/* reads the account as
// /api/auth/* does, for a member of <id> alone; removed, the member is
// refused there and keeps the unprefixed routes, to sign in and recover, and
// signing out works either way. A workspace role grants nothing in auth.
func TestPrefixedAccountRoutesNeedMembership(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	b := made(t, c, "Beta")
	m, u := joined(t, c, a.ID, "member")

	for _, path := range []string{"/api/auth/me", "/api/auth/sessions"} {
		m.Get(path).Want(http.StatusOK)
		m.Get(in(a.ID) + path).Want(http.StatusOK)
		c.Get(in(b.ID) + path).Want(http.StatusOK)
		m.Get(in(b.ID) + path).Want(http.StatusForbidden)
	}
	var me auth.User
	m.Get(in(a.ID) + "/api/auth/me").Want(http.StatusOK).JSON(&me)
	if me.ID != u.ID || me.Role != "viewer" {
		t.Errorf("the prefixed me is %+v, want the account as it is, app role viewer", me)
	}
	m.Get(in(a.ID) + "/api/auth/users").Want(http.StatusForbidden) // the app role decides auth
	m.Get(in(a.ID) + "/api/workspaces").Want(http.StatusOK)
	m.Get(in(b.ID) + "/api/workspaces").Want(http.StatusForbidden)
	c.Fork().Get(in(a.ID) + "/api/auth/me").Want(http.StatusUnauthorized)

	c.Delete("/api/workspaces/" + id(a.ID) + "/members/" + id(u.ID)).Want(http.StatusNoContent)
	m.Get(in(a.ID) + "/api/auth/me").Want(http.StatusForbidden)
	m.Get(in(a.ID) + "/api/auth/sessions").Want(http.StatusForbidden)
	m.Get("/api/auth/me").Want(http.StatusOK)
	m.Get("/api/auth/sessions").Want(http.StatusOK)
	m.Post(in(a.ID)+"/api/auth/logout", nil).Want(http.StatusNoContent)
	m.Get("/api/auth/me").Want(http.StatusUnauthorized)
}

// A stream that drops and comes back says ready again, so a client that
// reads its data again on ready misses nothing the stream did not replay.
func TestLiveSaysReadyOnEveryConnect(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()
	hc := liveClient(t, srv, "owner@example.com")
	for range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/workspaces/live?workspace="+id(a.ID), nil)
		res, err := hc.Do(r)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("connect: %v %v", err, res)
		}
		sc := bufio.NewScanner(res.Body)
		ready := false
		for !ready && sc.Scan() {
			ready = sc.Text() == "event: ready"
		}
		res.Body.Close()
		cancel()
		if !ready {
			t.Fatal("a connect did not say ready")
		}
	}
}
