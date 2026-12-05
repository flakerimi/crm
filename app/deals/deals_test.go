package deals_test

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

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
	return startOn(t, filepath.Join(t.TempDir(), "data", "test.db"))
}

// startOn starts the app's modules over the database file at path: a second
// start on the same file is the app started again after an upgrade.
func startOn(t *testing.T, path string) *warptest.Client {
	t.Helper()
	return warptest.New(t, map[string]string{
		"DB_DRIVER":        "sqlite",
		"DB_URL":           "file:" + path,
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
	c.Post("/w/1/api/companies", map[string]any{"name": "alpha"}).Want(http.StatusCreated).JSON(&seed_companies)
	var seed_contacts data.Ref
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "alpha"}).Want(http.StatusCreated).JSON(&seed_contacts)

	var first, second deals.Deal
	c.Post("/w/1/api/deals", map[string]any{"title": "alpha", "amount": 0, "stage": "lead", "close_date": "2026-01-02T00:00:00Z", "company_id": seed_companies.ID, "contact_id": seed_contacts.ID, "notes": "alpha"}).Want(http.StatusCreated).JSON(&first)
	c.Post("/w/1/api/deals", map[string]any{"title": "bravo", "amount": 1, "stage": "qualified", "close_date": "2026-01-03T00:00:00Z", "company_id": seed_companies.ID, "contact_id": seed_contacts.ID, "notes": "bravo"}).Want(http.StatusCreated).JSON(&second)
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
		c.Get("/w/1/api/deals" + tc.query).Want(http.StatusOK).JSON(&l)
		if got := idsOf(l); !slices.Equal(got, tc.want) || l.Total != len(tc.want) {
			t.Errorf("GET /api/deals%s = %v of %d, want %v", tc.query, got, l.Total, tc.want)
		}
	}

	// Only title changes.
	var changed deals.Deal
	c.Patch("/w/1/api/deals/"+idOf(first), map[string]any{"title": "charlie"}).Want(http.StatusOK).JSON(&changed)
	if changed.Title != "charlie" || changed.ID != first.ID || !changed.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("PATCH title answered %+v", changed)
	}
	var shown deals.Deal
	c.Get("/w/1/api/deals/" + idOf(first)).Want(http.StatusOK).JSON(&shown)
	if shown.Title != "charlie" {
		t.Errorf("GET after the PATCH = %+v", shown)
	}

	c.Delete("/w/1/api/deals/" + idOf(second)).Want(http.StatusNoContent)
	c.Get("/w/1/api/deals/" + idOf(second)).Want(http.StatusNotFound)
	var left data.List[deals.Deal]
	c.Get("/w/1/api/deals").Want(http.StatusOK).JSON(&left)
	if got := idsOf(left); !slices.Equal(got, []int64{first.ID}) {
		t.Errorf("after the DELETE the list is %v, want only %d", got, first.ID)
	}

	// No session: every route is refused.
	anon := c.Fork()
	for name, r := range map[string]*warptest.Response{
		"list":   anon.Get("/w/1/api/deals"),
		"show":   anon.Get("/w/1/api/deals/" + idOf(first)),
		"create": anon.Post("/w/1/api/deals", map[string]any{"title": "bravo", "amount": 1, "stage": "qualified", "close_date": "2026-01-03T00:00:00Z", "company_id": seed_companies.ID, "contact_id": seed_contacts.ID, "notes": "bravo"}),
		"update": anon.Patch("/w/1/api/deals/"+idOf(first), map[string]any{"title": "alpha"}),
		"remove": anon.Delete("/w/1/api/deals/" + idOf(first)),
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
	c.Post("/w/1/api/deals", map[string]any{"title": "Fibre for Acme", "stage": "proposal", "amount": 1200.5}).Want(http.StatusCreated).JSON(&open)
	c.Post("/w/1/api/deals", map[string]any{"title": "Globex renewal", "stage": "won", "amount": 800}).Want(http.StatusCreated).JSON(&won)

	var l data.List[deals.Deal]
	c.Get("/w/1/api/deals?filter[stage]=won").Want(http.StatusOK).JSON(&l)
	if got := idsOf(l); !slices.Equal(got, []int64{won.ID}) {
		t.Errorf("won deals = %v, want only %d", got, won.ID)
	}

	c.Post("/w/1/api/deals", map[string]any{"title": "Bad", "stage": "maybe"}).Want(http.StatusUnprocessableEntity)
	c.Post("/w/1/api/deals", map[string]any{"title": "Bad", "stage": "lead", "amount": -1}).Want(http.StatusUnprocessableEntity)
	c.Post("/w/1/api/deals", map[string]any{"stage": "lead"}).Want(http.StatusUnprocessableEntity)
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
		c.Post("/w/1/api/deals", d).Want(http.StatusCreated)
	}
	var s deals.PipelineStats
	c.Get("/w/1/api/deals/stats").Want(http.StatusOK).JSON(&s)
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
	if e := c.Fork().Get("/w/1/api/deals/stats").Want(http.StatusUnauthorized).Error(); e.Code != "unauthorized" {
		t.Errorf("stats without a session: %+v", e)
	}
}

// The pipeline adds up every deal, however many: past the 5000 the first
// version stopped at, 230 deals made over HTTP and 5000 more written
// straight to the table are all in the totals and in their stage.
func TestPipelineStatsCountEveryDeal(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	for i := 0; i < 230; i++ {
		c.Post("/w/1/api/deals", map[string]any{"title": "d" + strconv.Itoa(i), "stage": "lead", "amount": 10}).Want(http.StatusCreated)
	}
	db := data.For(c.App)
	ctx := t.Context()
	at := db.Now().Format("2006-01-02T15:04:05.000000000Z")
	if err := db.Tx(ctx, func(ctx context.Context) error {
		for i := 0; i < 5000; i++ {
			if _, err := db.Exec(ctx, `INSERT INTO deals (workspace_id, title, amount, stage, notes, created_at, updated_at) VALUES (1, ?, 1, 'lost', '', ?, ?)`, "bulk"+strconv.Itoa(i), at, at); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var s deals.PipelineStats
	c.Get("/w/1/api/deals/stats").Want(http.StatusOK).JSON(&s)
	if s.Deals != 5230 || s.ByStage[0].Deals != 230 || s.ByStage[0].Value != 2300 || s.OpenValue != 2300 || s.ByStage[4].Deals != 5000 || s.ByStage[4].Value != 5000 {
		t.Errorf("stats = %d deals, lead %+v, lost %+v, open %v; want 5230, 230 lead worth 2300, 5000 lost worth 5000", s.Deals, s.ByStage[0], s.ByStage[4], s.OpenValue)
	}
}

// A deal is won when its stage becomes won: won_at is set then and kept
// through edits that leave the stage alone, so a deal won last month and
// renamed this month is not won this month. Leaving won clears it.
func TestWonAtIsTheMomentOfWinning(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	db := data.For(c.App)
	now := time.Now().UTC()
	lastMonth := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	db.SetClock(func() time.Time { return lastMonth })

	var old, fresh deals.Deal
	c.Post("/w/1/api/deals", map[string]any{"title": "Old", "stage": "proposal"}).Want(http.StatusCreated).JSON(&old)
	c.Patch("/w/1/api/deals/"+idOf(old), map[string]any{"stage": "won"}).Want(http.StatusOK)

	db.SetClock(func() time.Time { return now })
	c.Patch("/w/1/api/deals/"+idOf(old), map[string]any{"title": "Old, renamed"}).Want(http.StatusOK)
	c.Post("/w/1/api/deals", map[string]any{"title": "Fresh", "stage": "won"}).Want(http.StatusCreated).JSON(&fresh)

	var got deals.Deal
	c.Get("/w/1/api/deals/" + idOf(old)).Want(http.StatusOK).JSON(&got)
	if got.WonAt == nil || !got.WonAt.Equal(lastMonth) {
		t.Errorf("won_at of the renamed deal = %v, want %v", got.WonAt, lastMonth)
	}
	var s deals.PipelineStats
	c.Get("/w/1/api/deals/stats").Want(http.StatusOK).JSON(&s)
	if s.WonThisMonth != 1 {
		t.Errorf("won this month = %d, want 1 (only Fresh)", s.WonThisMonth)
	}

	c.Patch("/w/1/api/deals/"+idOf(fresh), map[string]any{"stage": "lost"}).Want(http.StatusOK)
	c.Get("/w/1/api/deals/" + idOf(fresh)).Want(http.StatusOK).JSON(&got)
	if got.WonAt != nil {
		t.Errorf("won_at after leaving won = %v, want none", got.WonAt)
	}

	// won_at is the server's: a body that sends it is refused.
	c.Patch("/w/1/api/deals/"+idOf(old), map[string]any{"won_at": now.Format(time.RFC3339)}).Want(http.StatusBadRequest)
}

// legacyDeals writes deals as the app kept them before won_at and
// seen_stage, straight to the table, then starts the app again on the same
// file, as an upgrade does, signed in as the owner. It answers the new
// client and the deals' paths, in the order of stages.
func legacyDeals(t *testing.T, stages ...string) (*warptest.Client, []string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data", "test.db")
	before := startOn(t, path)
	db := data.For(before.App)
	at := db.Now().Format("2006-01-02T15:04:05.000000000Z")
	paths := []string{}
	for i, stage := range stages {
		res, err := db.Exec(t.Context(), `INSERT INTO deals (title, amount, stage, notes, seen_stage, created_at, updated_at) VALUES (?, 900, ?, '', '', ?, ?)`, "Legacy "+strconv.Itoa(i), stage, at, at)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		paths = append(paths, "/w/1/api/deals/"+strconv.FormatInt(id, 10))
	}
	after := startOn(t, path)
	authtest.Owner(t, after)
	return after, paths
}

// wonThisMonth is the dashboard's count of deals won this month.
func wonThisMonth(c *warptest.Client) int {
	var s deals.PipelineStats
	c.Get("/w/1/api/deals/stats").Want(http.StatusOK).JSON(&s)
	return s.WonThisMonth
}

// A won deal from before won_at has none, and when it was won is not known:
// renaming it keeps it unknown and out of won this month. Leaving won and
// winning it again is a real win, and is stamped then.
func TestLegacyWonDealKeepsAnUnknownWinDate(t *testing.T) {
	c, paths := legacyDeals(t, "won")
	path := paths[0]
	start := data.For(c.App).Now()

	var got deals.Deal
	c.Patch(path, map[string]any{"title": "Legacy, renamed"}).Want(http.StatusOK)
	c.Get(path).Want(http.StatusOK).JSON(&got)
	if got.WonAt != nil || wonThisMonth(c) != 0 {
		t.Fatalf("after a rename the legacy deal has won_at %v and won this month is %d, want none and 0", got.WonAt, wonThisMonth(c))
	}

	c.Patch(path, map[string]any{"stage": "lost"}).Want(http.StatusOK)
	c.Get(path).Want(http.StatusOK).JSON(&got)
	if got.WonAt != nil {
		t.Fatalf("after leaving won, won_at = %v, want none", got.WonAt)
	}

	c.Patch(path, map[string]any{"stage": "won"}).Want(http.StatusOK)
	c.Get(path).Want(http.StatusOK).JSON(&got)
	if got.WonAt == nil || got.WonAt.Before(start) || wonThisMonth(c) != 1 {
		t.Errorf("after winning it again, won_at = %v and won this month = %d, want a time now and 1", got.WonAt, wonThisMonth(c))
	}
}

// A deal from before the upgrade that is not won, whose first edit after it
// moves it into won, is won then: the app knows its stage from the start.
func TestLegacyOpenDealWonByItsFirstEdit(t *testing.T) {
	c, paths := legacyDeals(t, "proposal")
	start := data.For(c.App).Now()

	c.Patch(paths[0], map[string]any{"stage": "won"}).Want(http.StatusOK)
	var got deals.Deal
	c.Get(paths[0]).Want(http.StatusOK).JSON(&got)
	if got.WonAt == nil || got.WonAt.Before(start) || wonThisMonth(c) != 1 {
		t.Errorf("after its first edit into won, won_at = %v and won this month = %d, want a time now and 1", got.WonAt, wonThisMonth(c))
	}
}
