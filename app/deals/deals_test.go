package deals_test

import (
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/flakerimi/weft/warp/auth/authtest"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/warptest"

	"crm/app"
	"crm/app/deals"

	_ "modernc.org/sqlite"
)

// start starts the app's modules over a database file of the test's own.
func start(t *testing.T) *warptest.Client {
	t.Helper()
	return warptest.New(t, map[string]string{
		"DB_DRIVER":        "sqlite",
		"DB_URL":           "file:" + filepath.Join(t.TempDir(), "data", "test.db"),
		"AUTH_SECRET":      "a secret for tests that is long enough to sign",
		"AUTH_OWNER_EMAIL": "owner@example.com",
	}, app.Modules()...)
}

// idsOf lists the ids of a page of deals, in order.
func idsOf(l data.List[deals.Deal]) []int64 {
	out := []int64{}
	for _, v := range l.Items {
		out = append(out, v.ID)
	}
	return out
}

// idOf is the deal's id as a path segment.
func idOf(v deals.Deal) string { return strconv.FormatInt(v.ID, 10) }

// The story over HTTP, as weft scaffold wrote it: the owner signs in and
// makes two deals, lists them sorted, searched and filtered, changes one
// field of one and deletes the other; with no session every route is refused.
func TestStory(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	var seed_companies data.Ref
	c.Post("/api/companies", map[string]any{"name": "alpha"}).Want(http.StatusCreated).JSON(&seed_companies)
	var seed_contacts data.Ref
	c.Post("/api/contacts", map[string]any{"first_name": "alpha"}).Want(http.StatusCreated).JSON(&seed_contacts)

	var first, second deals.Deal
	c.Post("/api/deals", map[string]any{"title": "alpha", "amount": 0, "stage": "lead", "close_date": "2026-01-02T00:00:00Z", "company_id": seed_companies.ID, "contact_id": seed_contacts.ID, "notes": "alpha"}).Want(http.StatusCreated).JSON(&first)
	c.Post("/api/deals", map[string]any{"title": "bravo", "amount": 1, "stage": "qualified", "close_date": "2026-01-03T00:00:00Z", "company_id": seed_companies.ID, "contact_id": seed_contacts.ID, "notes": "bravo"}).Want(http.StatusCreated).JSON(&second)
	if first.ID == 0 || second.ID == 0 || first.ID == second.ID || first.CreatedAt.IsZero() {
		t.Fatalf("POST answered %+v and %+v", first, second)
	}
	if first.Company == nil || first.Company.ID != seed_companies.ID {
		t.Fatalf("first.Company = %+v, want id %d", first.Company, seed_companies.ID)
	}
	if first.Contact == nil || first.Contact.ID != seed_contacts.ID {
		t.Fatalf("first.Contact = %+v, want id %d", first.Contact, seed_contacts.ID)
	}

	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"?sort=id", []int64{first.ID, second.ID}},
		{"?sort=-id", []int64{second.ID, first.ID}},
		{"?q=bravo&sort=id", []int64{second.ID}},
		{"?filter%5Bstage%5D=qualified&sort=id", []int64{second.ID}},
	} {
		var l data.List[deals.Deal]
		c.Get("/api/deals" + tc.query).Want(http.StatusOK).JSON(&l)
		if got := idsOf(l); !slices.Equal(got, tc.want) || l.Total != len(tc.want) {
			t.Errorf("GET /api/deals%s = %v of %d, want %v", tc.query, got, l.Total, tc.want)
		}
	}

	// Only title changes.
	var changed deals.Deal
	c.Patch("/api/deals/"+idOf(first), map[string]any{"title": "charlie"}).Want(http.StatusOK).JSON(&changed)
	if changed.Title != "charlie" || changed.ID != first.ID || !changed.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("PATCH title answered %+v", changed)
	}
	var shown deals.Deal
	c.Get("/api/deals/" + idOf(first)).Want(http.StatusOK).JSON(&shown)
	if shown.Title != "charlie" {
		t.Errorf("GET after the PATCH = %+v", shown)
	}

	c.Delete("/api/deals/" + idOf(second)).Want(http.StatusNoContent)
	c.Get("/api/deals/" + idOf(second)).Want(http.StatusNotFound)
	var left data.List[deals.Deal]
	c.Get("/api/deals").Want(http.StatusOK).JSON(&left)
	if got := idsOf(left); !slices.Equal(got, []int64{first.ID}) {
		t.Errorf("after the DELETE the list is %v, want only %d", got, first.ID)
	}

	// No session: every route is refused.
	anon := c.Fork()
	for name, r := range map[string]*warptest.Response{
		"list":   anon.Get("/api/deals"),
		"show":   anon.Get("/api/deals/" + idOf(first)),
		"create": anon.Post("/api/deals", map[string]any{"title": "bravo", "amount": 1, "stage": "qualified", "close_date": "2026-01-03T00:00:00Z", "company_id": seed_companies.ID, "contact_id": seed_contacts.ID, "notes": "bravo"}),
		"update": anon.Patch("/api/deals/"+idOf(first), map[string]any{"title": "alpha"}),
		"remove": anon.Delete("/api/deals/" + idOf(first)),
	} {
		if e := r.Want(http.StatusUnauthorized).Error(); e.Code != "unauthorized" {
			t.Errorf("%s without a session: %+v", name, e)
		}
	}
}

// The pipeline: deals filter by stage, a stage outside the five is refused,
// and so is a negative amount.
func TestPipelineStages(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	var open, won deals.Deal
	c.Post("/api/deals", map[string]any{"title": "Fibre for Acme", "stage": "proposal", "amount": 1200.5}).Want(http.StatusCreated).JSON(&open)
	c.Post("/api/deals", map[string]any{"title": "Globex renewal", "stage": "won", "amount": 800}).Want(http.StatusCreated).JSON(&won)

	var l data.List[deals.Deal]
	c.Get("/api/deals?filter[stage]=won").Want(http.StatusOK).JSON(&l)
	if got := idsOf(l); !slices.Equal(got, []int64{won.ID}) {
		t.Errorf("won deals = %v, want only %d", got, won.ID)
	}

	c.Post("/api/deals", map[string]any{"title": "Bad", "stage": "maybe"}).Want(http.StatusUnprocessableEntity)
	c.Post("/api/deals", map[string]any{"title": "Bad", "stage": "lead", "amount": -1}).Want(http.StatusUnprocessableEntity)
	c.Post("/api/deals", map[string]any{"stage": "lead"}).Want(http.StatusUnprocessableEntity)
}

// GET /api/deals/stats is the pipeline the dashboard draws: each stage's
// deals and value in the stage order, the open value (lead, qualified and
// proposal), what was won and how many were won this month; with no session
// it is refused.
func TestPipelineStats(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	for _, d := range []map[string]any{
		{"title": "a", "stage": "lead", "amount": 100},
		{"title": "b", "stage": "proposal", "amount": 250.5},
		{"title": "c", "stage": "won", "amount": 1000},
		{"title": "d", "stage": "won", "amount": 500},
		{"title": "e", "stage": "lost", "amount": 70},
	} {
		c.Post("/api/deals", d).Want(http.StatusCreated)
	}
	var s deals.PipelineStats
	c.Get("/api/deals/stats").Want(http.StatusOK).JSON(&s)
	if s.Deals != 5 || s.OpenValue != 350.5 || s.WonValue != 1500 || s.WonThisMonth != 2 {
		t.Errorf("stats = %+v, want 5 deals, 350.5 open, 1500 won, 2 won this month", s)
	}
	want := []deals.StageTotal{
		{Stage: "lead", Deals: 1, Value: 100},
		{Stage: "qualified", Deals: 0, Value: 0},
		{Stage: "proposal", Deals: 1, Value: 250.5},
		{Stage: "won", Deals: 2, Value: 1500},
		{Stage: "lost", Deals: 1, Value: 70},
	}
	if !slices.Equal(s.ByStage, want) {
		t.Errorf("by stage = %+v, want %+v", s.ByStage, want)
	}
	if e := c.Fork().Get("/api/deals/stats").Want(http.StatusUnauthorized).Error(); e.Code != "unauthorized" {
		t.Errorf("stats without a session: %+v", e)
	}
}
