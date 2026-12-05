package activities_test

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
	"crm/app/activities"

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

// idsOf lists the ids of a page of activities, in order.
func idsOf(l data.List[activities.Activity]) []int64 {
	out := []int64{}
	for _, v := range l.Items {
		out = append(out, v.ID)
	}
	return out
}

// idOf is the activity's id as a path segment.
func idOf(v activities.Activity) string { return strconv.FormatInt(v.ID, 10) }

// The story over HTTP, as weft scaffold wrote it: the owner signs in and
// makes two activities, lists them sorted, searched and filtered, changes one
// field of one and deletes the other; with no session every route is refused.
func TestStory(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	var seed_contacts data.Ref
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "alpha"}).Want(http.StatusCreated).JSON(&seed_contacts)
	var seed_deals data.Ref
	c.Post("/w/1/api/deals", map[string]any{"title": "alpha", "stage": "lead"}).Want(http.StatusCreated).JSON(&seed_deals)

	var first, second activities.Activity
	c.Post("/w/1/api/activities", map[string]any{"kind": "note", "subject": "alpha", "body": "alpha", "due_at": "2026-01-02T03:04:05Z", "done": false, "contact_id": seed_contacts.ID, "deal_id": seed_deals.ID}).Want(http.StatusCreated).JSON(&first)
	c.Post("/w/1/api/activities", map[string]any{"kind": "call", "subject": "bravo", "body": "bravo", "due_at": "2026-01-03T04:04:05Z", "done": true, "contact_id": seed_contacts.ID, "deal_id": seed_deals.ID}).Want(http.StatusCreated).JSON(&second)
	if first.ID == 0 || second.ID == 0 || first.ID == second.ID || first.CreatedAt.IsZero() {
		t.Fatalf("POST answered %+v and %+v", first, second)
	}
	if first.Contact == nil || first.Contact.ID != seed_contacts.ID {
		t.Fatalf("first.Contact = %+v, want id %d", first.Contact, seed_contacts.ID)
	}
	if first.Deal == nil || first.Deal.ID != seed_deals.ID {
		t.Fatalf("first.Deal = %+v, want id %d", first.Deal, seed_deals.ID)
	}

	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"?sort=id", []int64{first.ID, second.ID}},
		{"?sort=-id", []int64{second.ID, first.ID}},
		{"?q=bravo&sort=id", []int64{second.ID}},
		{"?filter%5Bkind%5D=call&sort=id", []int64{second.ID}},
	} {
		var l data.List[activities.Activity]
		c.Get("/w/1/api/activities" + tc.query).Want(http.StatusOK).JSON(&l)
		if got := idsOf(l); !slices.Equal(got, tc.want) || l.Total != len(tc.want) {
			t.Errorf("GET /api/activities%s = %v of %d, want %v", tc.query, got, l.Total, tc.want)
		}
	}

	// Only kind changes.
	var changed activities.Activity
	c.Patch("/w/1/api/activities/"+idOf(first), map[string]any{"kind": "email"}).Want(http.StatusOK).JSON(&changed)
	if changed.Kind != "email" || changed.ID != first.ID || !changed.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("PATCH kind answered %+v", changed)
	}
	var shown activities.Activity
	c.Get("/w/1/api/activities/" + idOf(first)).Want(http.StatusOK).JSON(&shown)
	if shown.Kind != "email" {
		t.Errorf("GET after the PATCH = %+v", shown)
	}

	c.Delete("/w/1/api/activities/" + idOf(second)).Want(http.StatusNoContent)
	c.Get("/w/1/api/activities/" + idOf(second)).Want(http.StatusNotFound)
	var left data.List[activities.Activity]
	c.Get("/w/1/api/activities").Want(http.StatusOK).JSON(&left)
	if got := idsOf(left); !slices.Equal(got, []int64{first.ID}) {
		t.Errorf("after the DELETE the list is %v, want only %d", got, first.ID)
	}

	// No session: every route is refused.
	anon := c.Fork()
	for name, r := range map[string]*warptest.Response{
		"list":   anon.Get("/w/1/api/activities"),
		"show":   anon.Get("/w/1/api/activities/" + idOf(first)),
		"create": anon.Post("/w/1/api/activities", map[string]any{"kind": "call", "subject": "bravo", "body": "bravo", "due_at": "2026-01-03T04:04:05Z", "done": true, "contact_id": seed_contacts.ID, "deal_id": seed_deals.ID}),
		"update": anon.Patch("/w/1/api/activities/"+idOf(first), map[string]any{"kind": "note"}),
		"remove": anon.Delete("/w/1/api/activities/" + idOf(first)),
	} {
		if e := r.Want(http.StatusUnauthorized).Error(); e.Code != "unauthorized" {
			t.Errorf("%s without a session: %+v", name, e)
		}
	}
}

// What is owed: open activities of a deal, filtered by deal and by done;
// a kind outside the four is refused.
func TestOpenActivitiesOfADeal(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	var deal data.Ref
	c.Post("/w/1/api/deals", map[string]any{"title": "Fibre for Acme", "stage": "lead"}).Want(http.StatusCreated).JSON(&deal)
	d := strconv.FormatInt(deal.ID, 10)

	var call, sent activities.Activity
	c.Post("/w/1/api/activities", map[string]any{"kind": "call", "subject": "Call back", "deal_id": deal.ID}).Want(http.StatusCreated).JSON(&call)
	c.Post("/w/1/api/activities", map[string]any{"kind": "email", "subject": "Quote sent", "deal_id": deal.ID, "done": true}).Want(http.StatusCreated).JSON(&sent)
	c.Post("/w/1/api/activities", map[string]any{"kind": "note", "subject": "Unrelated"}).Want(http.StatusCreated)

	var l data.List[activities.Activity]
	c.Get("/w/1/api/activities?filter[deal_id]=" + d + "&filter[done]=false").Want(http.StatusOK).JSON(&l)
	if got := idsOf(l); !slices.Equal(got, []int64{call.ID}) {
		t.Errorf("open activities of the deal = %v, want only %d", got, call.ID)
	}

	c.Post("/w/1/api/activities", map[string]any{"kind": "fax", "subject": "No"}).Want(http.StatusUnprocessableEntity)
}
