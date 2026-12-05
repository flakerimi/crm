package companies_test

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
	"crm/app/companies"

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

// idsOf lists the ids of a page of companies, in order.
func idsOf(l data.List[companies.Company]) []int64 {
	out := []int64{}
	for _, v := range l.Items {
		out = append(out, v.ID)
	}
	return out
}

// idOf is the company's id as a path segment.
func idOf(v companies.Company) string { return strconv.FormatInt(v.ID, 10) }

// The story over HTTP, as weft scaffold wrote it: the owner signs in and
// makes two companies, lists them sorted, searched and filtered, changes one
// field of one and deletes the other; with no session every route is refused.
func TestStory(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)

	var first, second companies.Company
	c.Post("/w/1/api/companies", map[string]any{"name": "alpha", "domain": "https://example.com/alpha", "industry": "alpha", "phone": "alpha", "address": "alpha"}).Want(http.StatusCreated).JSON(&first)
	c.Post("/w/1/api/companies", map[string]any{"name": "bravo", "domain": "https://example.com/bravo", "industry": "bravo", "phone": "bravo", "address": "bravo"}).Want(http.StatusCreated).JSON(&second)
	if first.ID == 0 || second.ID == 0 || first.ID == second.ID || first.CreatedAt.IsZero() {
		t.Fatalf("POST answered %+v and %+v", first, second)
	}

	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"?sort=id", []int64{first.ID, second.ID}},
		{"?sort=-id", []int64{second.ID, first.ID}},
		{"?q=bravo&sort=id", []int64{second.ID}},
	} {
		var l data.List[companies.Company]
		c.Get("/w/1/api/companies" + tc.query).Want(http.StatusOK).JSON(&l)
		if got := idsOf(l); !slices.Equal(got, tc.want) || l.Total != len(tc.want) {
			t.Errorf("GET /api/companies%s = %v of %d, want %v", tc.query, got, l.Total, tc.want)
		}
	}

	// Only name changes.
	var changed companies.Company
	c.Patch("/w/1/api/companies/"+idOf(first), map[string]any{"name": "charlie"}).Want(http.StatusOK).JSON(&changed)
	if changed.Name != "charlie" || changed.ID != first.ID || !changed.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("PATCH name answered %+v", changed)
	}
	var shown companies.Company
	c.Get("/w/1/api/companies/" + idOf(first)).Want(http.StatusOK).JSON(&shown)
	if shown.Name != "charlie" {
		t.Errorf("GET after the PATCH = %+v", shown)
	}

	c.Delete("/w/1/api/companies/" + idOf(second)).Want(http.StatusNoContent)
	c.Get("/w/1/api/companies/" + idOf(second)).Want(http.StatusNotFound)
	var left data.List[companies.Company]
	c.Get("/w/1/api/companies").Want(http.StatusOK).JSON(&left)
	if got := idsOf(left); !slices.Equal(got, []int64{first.ID}) {
		t.Errorf("after the DELETE the list is %v, want only %d", got, first.ID)
	}

	// No session: every route is refused.
	anon := c.Fork()
	for name, r := range map[string]*warptest.Response{
		"list":   anon.Get("/w/1/api/companies"),
		"show":   anon.Get("/w/1/api/companies/" + idOf(first)),
		"create": anon.Post("/w/1/api/companies", map[string]any{"name": "bravo", "domain": "https://example.com/bravo", "industry": "bravo", "phone": "bravo", "address": "bravo"}),
		"update": anon.Patch("/w/1/api/companies/"+idOf(first), map[string]any{"name": "alpha"}),
		"remove": anon.Delete("/w/1/api/companies/" + idOf(first)),
	} {
		if e := r.Want(http.StatusUnauthorized).Error(); e.Code != "unauthorized" {
			t.Errorf("%s without a session: %+v", name, e)
		}
	}
}
