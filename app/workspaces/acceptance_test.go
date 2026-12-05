package workspaces_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/warptest"

	"crm/app/companies"
	"crm/app/deals"
	"crm/app/workspaces"
)

// stream is an open live stream of one workspace, read line by line.
type stream struct {
	t     *testing.T
	lines chan string
	done  chan struct{}
}

// openStream opens workspace ws's stream on srv as hc, and waits for ready.
func openStream(t *testing.T, ctx context.Context, srv *httptest.Server, hc *http.Client, ws int64) *stream {
	t.Helper()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/workspaces/live?workspace="+id(ws), nil)
	res, err := hc.Do(r)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the stream of %d: %v %v", ws, err, res)
	}
	s := &stream{t: t, lines: make(chan string, 256), done: make(chan struct{})}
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
		t.Fatalf("the stream began with %q", l)
	}
	return s
}

func (s *stream) next() string {
	s.t.Helper()
	select {
	case l := <-s.lines:
		return l
	case <-time.After(5 * time.Second):
		s.t.Fatal("no event in 5 seconds")
		return ""
	}
}

// none checks the stream sent nothing more in a while.
func (s *stream) none() {
	s.t.Helper()
	select {
	case l := <-s.lines:
		s.t.Errorf("the stream sent %s, which is not its workspace's", l)
	case <-time.After(200 * time.Millisecond):
	}
}

// change is the data line of a change.
func change(ws int64, resource, action string, rid int64) string {
	return fmt.Sprintf(`data: {"workspace_id":%d,"resource":"%s","action":"%s","id":%d}`, ws, resource, action, rid)
}

// The PRD's two-workspace sales workflow, end to end: an owner of two
// workspaces invites a salesperson into both with different roles and a
// viewer into one; the salesperson works a deal from lead to won in one and
// can only read the other; lists, details, relation choices, search,
// totals and live events never cross; and removing the salesperson ends
// what an open session and stream may do there at once.
func TestTwoWorkspaceSalesWorkflow(t *testing.T) {
	defer workspaces.SetHeartbeat(100 * time.Millisecond)()
	c := start(t)
	acme := owned(t, c)
	c.Patch("/api/workspaces/"+id(acme.ID), map[string]any{"name": "Acme"}).Want(http.StatusOK)
	bolt := made(t, c, "Bolt")

	// Invitations: the salesperson is a member of Acme and a viewer of
	// Bolt, the viewer a viewer of Acme.
	_, tok := invite(t, c, acme.ID, "sam@example.com", "member")
	sam := join(t, c, tok, "sam@example.com")
	_, tok = invite(t, c, bolt.ID, "sam@example.com", "viewer")
	sam.Post("/api/workspaces/invitation/accept", map[string]any{"token": tok}).Want(http.StatusOK)
	_, tok = invite(t, c, acme.ID, "vic@example.com", "viewer")
	vic := join(t, c, tok, "vic@example.com")
	roles := map[string]string{}
	for _, v := range mine(sam) {
		roles[v.Name] = v.Role
	}
	if roles["Acme"] != "member" || roles["Bolt"] != "viewer" || len(roles) != 2 {
		t.Fatalf("Sam has %v", roles)
	}

	srv := httptest.NewServer(c.App.Handler())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	samLive := liveClient(t, srv, "sam@example.com")
	acmeStream := openStream(t, ctx, srv, samLive, acme.ID)
	boltStream := openStream(t, ctx, srv, samLive, bolt.ID)

	// Bolt's own records, made by the owner.
	A, B := in(acme.ID), in(bolt.ID)
	var boltCo companies.Company
	c.Post(B+"/api/companies", map[string]any{"name": "Northwind"}).Want(http.StatusCreated).JSON(&boltCo)
	if l := boltStream.next(); l != change(bolt.ID, "companies", "created", boltCo.ID) {
		t.Errorf("Bolt's stream: %s", l)
	}
	acmeStream.none()
	c.Post(B+"/api/deals", map[string]any{"title": "Bolt big", "amount": 900, "stage": "won", "company_id": boltCo.ID}).Want(http.StatusCreated)
	boltStream.next()

	// Sam works a deal in Acme: a company, a contact on it, a deal, a
	// meeting with a follow-up, and the stages to won.
	var co companies.Company
	sam.Post(A+"/api/companies", map[string]any{"name": "Northwind Traders"}).Want(http.StatusCreated).JSON(&co)
	if l := acmeStream.next(); l != change(acme.ID, "companies", "created", co.ID) {
		t.Errorf("Acme's stream: %s", l)
	}
	boltStream.none()
	var contact map[string]any
	sam.Post(A+"/api/contacts", map[string]any{"first_name": "Nancy", "company_id": co.ID}).Want(http.StatusCreated).JSON(&contact)
	cid := int64(contact["id"].(float64))
	var d deals.Deal
	sam.Post(A+"/api/deals", map[string]any{"title": "Northwind renewal", "amount": 120, "stage": "lead", "company_id": co.ID, "contact_id": cid}).Want(http.StatusCreated).JSON(&d)
	sam.Post(A+"/api/activities", map[string]any{"kind": "meeting", "subject": "Kick-off", "deal_id": d.ID, "contact_id": cid, "due_at": "2026-12-10T09:00:00Z"}).Want(http.StatusCreated)
	for _, stage := range []string{"qualified", "proposal", "won"} {
		sam.Patch(A+"/api/deals/"+id(d.ID), map[string]any{"stage": stage}).Want(http.StatusOK)
	}
	for range 6 {
		if l := acmeStream.next(); !strings.HasPrefix(l, fmt.Sprintf(`data: {"workspace_id":%d,`, acme.ID)) {
			t.Errorf("Acme's stream: %s", l)
		}
	}
	boltStream.none()

	// Totals are each workspace's own, for each who may read them.
	var sa, sb, va deals.PipelineStats
	sam.Get(A + "/api/deals/stats").Want(http.StatusOK).JSON(&sa)
	sam.Get(B + "/api/deals/stats").Want(http.StatusOK).JSON(&sb)
	vic.Get(A + "/api/deals/stats").Want(http.StatusOK).JSON(&va)
	if sa.Deals != 1 || sa.WonValue != 120 || sa.WonThisMonth != 1 || sb.Deals != 1 || sb.WonValue != 900 || va.WonValue != 120 {
		t.Errorf("stats: Acme %+v, Bolt %+v, Acme for Vic %+v", sa, sb, va)
	}
	vic.Get(B + "/api/deals/stats").Want(http.StatusForbidden)

	// Lists, details, choices and search never cross; ids of the other are
	// unknown in the words of a missing one.
	for _, tc := range []struct {
		who  *warptest.Client
		path string
		want int
	}{
		{sam, A + "/api/companies?q=Northwind", 1},
		{sam, B + "/api/companies?q=Northwind", 1},
		{sam, A + "/api/deals", 1},
		{sam, B + "/api/deals", 1},
		{vic, A + "/api/activities", 1},
		{sam, B + "/api/activities", 0},
	} {
		var l data.List[map[string]any]
		tc.who.Get(tc.path).Want(http.StatusOK).JSON(&l)
		if l.Total != tc.want {
			t.Errorf("%s holds %d, want %d", tc.path, l.Total, tc.want)
		}
	}
	var choices []data.Ref
	sam.Get(B + "/api/companies/all").Want(http.StatusOK).JSON(&choices)
	if len(choices) != 1 || choices[0].ID != boltCo.ID {
		t.Errorf("Bolt's company choices %+v", choices)
	}
	missing := sam.Get(B + "/api/deals/999999").Want(http.StatusNotFound).Error().Message
	if got := sam.Get(B + "/api/deals/" + id(d.ID)).Want(http.StatusNotFound).Error().Message; got != strings.Replace(missing, "999999", id(d.ID), 1) {
		t.Errorf("Acme's deal from Bolt says %q", got)
	}

	// Roles: Sam reads Bolt and writes nothing there; Vic reads Acme only.
	sam.Post(B+"/api/companies", map[string]any{"name": "No"}).Want(http.StatusForbidden)
	sam.Patch(B+"/api/companies/"+id(boltCo.ID), map[string]any{"name": "No"}).Want(http.StatusForbidden)
	sam.Delete(A + "/api/deals/" + id(d.ID)).Want(http.StatusForbidden)
	vic.Post(A+"/api/activities", map[string]any{"kind": "note", "subject": "No"}).Want(http.StatusForbidden)
	vic.Get(B + "/api/companies").Want(http.StatusForbidden)

	// Removed from Acme, Sam's open session and stream lose Acme at once,
	// and keep Bolt.
	c.Delete("/api/workspaces/" + id(acme.ID) + "/members/" + userID(t, sam)).Want(http.StatusNoContent)
	sam.Get(A + "/api/deals").Want(http.StatusForbidden)
	sam.Get(A + "/api/auth/me").Want(http.StatusForbidden)
	sam.Get(B + "/api/deals").Want(http.StatusOK)
	select {
	case <-acmeStream.done:
	case <-time.After(5 * time.Second):
		t.Error("Sam's Acme stream stayed open after the removal")
	}
	c.Post(B+"/api/companies", map[string]any{"name": "Still Bolt"}).Want(http.StatusCreated)
	if l := boltStream.next(); !strings.HasPrefix(l, fmt.Sprintf(`data: {"workspace_id":%d,`, bolt.ID)) {
		t.Errorf("Bolt's stream after the removal: %s", l)
	}
}

// userID is the signed-in account's id, as a path segment.
func userID(t *testing.T, c *warptest.Client) string {
	t.Helper()
	var me struct {
		ID int64 `json:"id"`
	}
	c.Get("/api/auth/me").Want(http.StatusOK).JSON(&me)
	return id(me.ID)
}
