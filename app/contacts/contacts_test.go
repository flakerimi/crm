package contacts_test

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
	"crm/app/contacts"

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

// idsOf lists the ids of a page of contacts, in order.
func idsOf(l data.List[contacts.Contact]) []int64 {
	out := []int64{}
	for _, v := range l.Items {
		out = append(out, v.ID)
	}
	return out
}

// idOf is the contact's id as a path segment.
func idOf(v contacts.Contact) string { return strconv.FormatInt(v.ID, 10) }

// The story over HTTP, as weft scaffold wrote it: the owner signs in and
// makes two contacts, lists them sorted, searched and filtered, changes one
// field of one and deletes the other; with no session every route is refused.
func TestStory(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	var seed_companies data.Ref
	c.Post("/w/1/api/companies", map[string]any{"name": "alpha"}).Want(http.StatusCreated).JSON(&seed_companies)

	var first, second contacts.Contact
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "alpha", "last_name": "alpha", "email": "alpha@example.com", "phone": "alpha", "title": "alpha", "company_id": seed_companies.ID, "notes": "alpha"}).Want(http.StatusCreated).JSON(&first)
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "bravo", "last_name": "bravo", "email": "bravo@example.com", "phone": "bravo", "title": "bravo", "company_id": seed_companies.ID, "notes": "bravo"}).Want(http.StatusCreated).JSON(&second)
	if first.ID == 0 || second.ID == 0 || first.ID == second.ID || first.CreatedAt.IsZero() {
		t.Fatalf("POST answered %+v and %+v", first, second)
	}
	if first.Company == nil || first.Company.ID != seed_companies.ID {
		t.Fatalf("first.Company = %+v, want id %d", first.Company, seed_companies.ID)
	}

	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"?sort=id", []int64{first.ID, second.ID}},
		{"?sort=-id", []int64{second.ID, first.ID}},
		{"?q=bravo&sort=id", []int64{second.ID}},
	} {
		var l data.List[contacts.Contact]
		c.Get("/w/1/api/contacts" + tc.query).Want(http.StatusOK).JSON(&l)
		if got := idsOf(l); !slices.Equal(got, tc.want) || l.Total != len(tc.want) {
			t.Errorf("GET /api/contacts%s = %v of %d, want %v", tc.query, got, l.Total, tc.want)
		}
	}

	// Only first_name changes.
	var changed contacts.Contact
	c.Patch("/w/1/api/contacts/"+idOf(first), map[string]any{"first_name": "charlie"}).Want(http.StatusOK).JSON(&changed)
	if changed.FirstName != "charlie" || changed.ID != first.ID || !changed.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("PATCH first_name answered %+v", changed)
	}
	var shown contacts.Contact
	c.Get("/w/1/api/contacts/" + idOf(first)).Want(http.StatusOK).JSON(&shown)
	if shown.FirstName != "charlie" {
		t.Errorf("GET after the PATCH = %+v", shown)
	}

	c.Delete("/w/1/api/contacts/" + idOf(second)).Want(http.StatusNoContent)
	c.Get("/w/1/api/contacts/" + idOf(second)).Want(http.StatusNotFound)
	var left data.List[contacts.Contact]
	c.Get("/w/1/api/contacts").Want(http.StatusOK).JSON(&left)
	if got := idsOf(left); !slices.Equal(got, []int64{first.ID}) {
		t.Errorf("after the DELETE the list is %v, want only %d", got, first.ID)
	}

	// No session: every route is refused.
	anon := c.Fork()
	for name, r := range map[string]*warptest.Response{
		"list":   anon.Get("/w/1/api/contacts"),
		"show":   anon.Get("/w/1/api/contacts/" + idOf(first)),
		"create": anon.Post("/w/1/api/contacts", map[string]any{"first_name": "bravo", "last_name": "bravo", "email": "bravo@example.com", "phone": "bravo", "title": "bravo", "company_id": seed_companies.ID, "notes": "bravo"}),
		"update": anon.Patch("/w/1/api/contacts/"+idOf(first), map[string]any{"first_name": "alpha"}),
		"remove": anon.Delete("/w/1/api/contacts/" + idOf(first)),
	} {
		if e := r.Want(http.StatusUnauthorized).Error(); e.Code != "unauthorized" {
			t.Errorf("%s without a session: %+v", name, e)
		}
	}
}

// A company's page lists its people: contacts filter by company_id, and a
// contact may have no company at all.
func TestContactsOfACompany(t *testing.T) {
	c := start(t)
	authtest.Owner(t, c)
	var acme, globex data.Ref
	c.Post("/w/1/api/companies", map[string]any{"name": "Acme"}).Want(http.StatusCreated).JSON(&acme)
	c.Post("/w/1/api/companies", map[string]any{"name": "Globex"}).Want(http.StatusCreated).JSON(&globex)

	var ana, ben, cas contacts.Contact
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "Ana", "company_id": acme.ID}).Want(http.StatusCreated).JSON(&ana)
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "Ben", "company_id": globex.ID}).Want(http.StatusCreated).JSON(&ben)
	c.Post("/w/1/api/contacts", map[string]any{"first_name": "Cas"}).Want(http.StatusCreated).JSON(&cas)
	if cas.CompanyID != nil {
		t.Fatalf("a contact made without a company has company_id %v", *cas.CompanyID)
	}

	var l data.List[contacts.Contact]
	c.Get("/w/1/api/contacts?filter[company_id]=" + strconv.FormatInt(acme.ID, 10)).Want(http.StatusOK).JSON(&l)
	if got := idsOf(l); !slices.Equal(got, []int64{ana.ID}) {
		t.Errorf("contacts of Acme = %v, want only %d", got, ana.ID)
	}

	// A contact needs a first name.
	c.Post("/w/1/api/contacts", map[string]any{"last_name": "Nobody"}).Want(http.StatusUnprocessableEntity)
}
