package workspaces_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/flakerimi/weft/warp/auth/authtest"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/mail/mailtest"
	"github.com/flakerimi/weft/warp/warptest"

	"crm/app/workspaces"
)

var tokenIn = regexp.MustCompile(`/invitation#token=([A-Za-z0-9_-]+)`)

// invite invites email to workspace ws with role, as c, and returns the
// invitation and the token its mail carries.
func invite(t *testing.T, c *warptest.Client, ws int64, email, role string) (workspaces.WorkspaceInvitation, string) {
	t.Helper()
	var inv workspaces.WorkspaceInvitation
	c.Post("/api/workspaces/"+id(ws)+"/invitations", map[string]any{"email": email, "role": role}).Want(http.StatusCreated).JSON(&inv)
	msg := mailtest.Last(t, c.App, email)
	m := tokenIn.FindStringSubmatch(msg.Text)
	if m == nil {
		t.Fatalf("the invitation's mail has no link: %q", msg.Text)
	}
	for _, v := range mine(c) {
		if v.ID == ws && !strings.Contains(msg.Subject, v.Name) {
			t.Errorf("the mail does not name the workspace %q: %q", v.Name, msg.Subject)
		}
	}
	return inv, m[1]
}

// join takes the invitation of token as a new account, and signs it in.
func join(t *testing.T, c *warptest.Client, token, email string) *warptest.Client {
	t.Helper()
	f := c.Fork()
	f.Post("/api/workspaces/invitation/join", map[string]any{"token": token, "password": authtest.Password, "name": "New one"}).Want(http.StatusCreated)
	f.Post("/api/auth/login", map[string]string{"email": email, "password": authtest.Password}).Want(http.StatusOK)
	return f
}

// states is each invitation's address and state, newest first.
func states(c *warptest.Client, ws int64) []string {
	var l []workspaces.WorkspaceInvitation
	c.Get("/api/workspaces/" + id(ws) + "/invitations").Want(http.StatusOK).JSON(&l)
	out := []string{}
	for _, v := range l {
		out = append(out, v.Email+"="+v.State)
	}
	return out
}

const deadLink = "This invitation link does not work any more; ask for a new one."

// An invitation brings one address into one workspace with one role, once:
// as a new account or an existing one, never another's, and never after it
// is used, revoked or past its 7 days.
func TestInvitations(t *testing.T) {
	c := start(t)
	a := owned(t, c)

	inv, token := invite(t, c, a.ID, "new@example.com", "member")
	if inv.State != "pending" || inv.Role != "member" || inv.InvitedBy != "owner@example.com" {
		t.Errorf("made %+v", inv)
	}
	if strings.Contains(string(c.Get("/api/workspaces/"+id(a.ID)+"/invitations").Body), token) {
		t.Error("the list answers the token")
	}
	var view workspaces.InvitationView
	c.Fork().Post("/api/workspaces/invitation", map[string]any{"token": token}).Want(http.StatusOK).JSON(&view)
	if view.Workspace != "Main" || view.Email != "new@example.com" || view.Role != "member" || view.HasAccount {
		t.Errorf("the link says %+v", view)
	}
	n := join(t, c, token, "new@example.com")
	if l := mine(n); len(l) != 1 || l[0].ID != a.ID || l[0].Role != "member" {
		t.Errorf("the new account has %+v", l)
	}
	n.Post(in(a.ID)+"/api/companies", map[string]any{"name": "Mine"}).Want(http.StatusCreated)
	for _, r := range []*warptest.Response{
		c.Fork().Post("/api/workspaces/invitation", map[string]any{"token": token}),
		c.Fork().Post("/api/workspaces/invitation/join", map[string]any{"token": token, "password": authtest.Password, "name": "x"}),
		n.Post("/api/workspaces/invitation/accept", map[string]any{"token": token}),
		c.Fork().Post("/api/workspaces/invitation", map[string]any{"token": "nothing-at-all"}),
	} {
		if e := r.Want(http.StatusNotFound).Error(); e.Message != deadLink {
			t.Errorf("a used or unknown link says %q", e.Message)
		}
	}

	// An existing account accepts as itself, and only as itself.
	other, ou := authtest.As(t, c, "viewer")
	wrong, _ := authtest.As(t, c, "viewer")
	_, token = invite(t, c, a.ID, ou.Email, "administrator")
	c.Fork().Post("/api/workspaces/invitation", map[string]any{"token": token}).Want(http.StatusOK).JSON(&view)
	if !view.HasAccount {
		t.Errorf("an address with an account: %+v", view)
	}
	c.Fork().Post("/api/workspaces/invitation/join", map[string]any{"token": token, "password": authtest.Password, "name": "x"}).Want(http.StatusConflict)
	if e := wrong.Post("/api/workspaces/invitation/accept", map[string]any{"token": token}).Want(http.StatusForbidden).Error(); e.Message != "This invitation is for another address." {
		t.Errorf("another account accepting says %q", e.Message)
	}
	c.Fork().Post("/api/workspaces/invitation/accept", map[string]any{"token": token}).Want(http.StatusUnauthorized)
	var joined workspaces.View
	other.Post("/api/workspaces/invitation/accept", map[string]any{"token": token}).Want(http.StatusOK).JSON(&joined)
	if joined.ID != a.ID || joined.Role != "administrator" {
		t.Errorf("accepted %+v", joined)
	}

	// Who invites whom, and twice.
	admin := other
	admin.Post("/api/workspaces/"+id(a.ID)+"/invitations", map[string]any{"email": "boss@example.com", "role": "administrator"}).Want(http.StatusForbidden)
	admin.Post("/api/workspaces/"+id(a.ID)+"/invitations", map[string]any{"email": "boss@example.com", "role": "owner"}).Want(http.StatusForbidden)
	invite(t, admin, a.ID, "seller@example.com", "member")
	admin.Post("/api/workspaces/"+id(a.ID)+"/invitations", map[string]any{"email": "SELLER@example.com", "role": "viewer"}).Want(http.StatusConflict)
	admin.Post("/api/workspaces/"+id(a.ID)+"/invitations", map[string]any{"email": "new@example.com", "role": "viewer"}).Want(http.StatusConflict)
	admin.Post("/api/workspaces/"+id(a.ID)+"/invitations", map[string]any{"email": "not an address", "role": "viewer"}).Want(http.StatusUnprocessableEntity)
	n.Get("/api/workspaces/" + id(a.ID) + "/invitations").Want(http.StatusForbidden)
	n.Post("/api/workspaces/"+id(a.ID)+"/invitations", map[string]any{"email": "x@example.com", "role": "viewer"}).Want(http.StatusForbidden)
	b := made(t, c, "Beta")
	admin.Get("/api/workspaces/" + id(b.ID) + "/invitations").Want(http.StatusForbidden)

	// Revoked: dead, and listed so.
	inv, token = invite(t, c, a.ID, "revoked@example.com", "viewer")
	n.Delete("/api/workspaces/" + id(a.ID) + "/invitations/" + id(inv.ID)).Want(http.StatusForbidden)
	admin.Delete("/api/workspaces/" + id(b.ID) + "/invitations/" + id(inv.ID)).Want(http.StatusForbidden)
	c.Delete("/api/workspaces/" + id(b.ID) + "/invitations/" + id(inv.ID)).Want(http.StatusNotFound)
	admin.Delete("/api/workspaces/" + id(a.ID) + "/invitations/" + id(inv.ID)).Want(http.StatusNoContent)
	admin.Delete("/api/workspaces/" + id(a.ID) + "/invitations/" + id(inv.ID)).Want(http.StatusNoContent)
	c.Fork().Post("/api/workspaces/invitation", map[string]any{"token": token}).Want(http.StatusNotFound)
	c.Fork().Post("/api/workspaces/invitation/join", map[string]any{"token": token, "password": authtest.Password, "name": "x"}).Want(http.StatusNotFound)
	invite(t, c, a.ID, "revoked@example.com", "viewer") // revoked, it can be sent again

	// An owner's invitation to administrator is revoked by an owner alone.
	inv, _ = invite(t, c, a.ID, "deputy@example.com", "administrator")
	admin.Delete("/api/workspaces/" + id(a.ID) + "/invitations/" + id(inv.ID)).Want(http.StatusForbidden)

	// Past 7 days: dead, and listed as expired.
	_, token = invite(t, c, a.ID, "late@example.com", "viewer")
	db := data.For(c.App)
	db.SetClock(func() time.Time { return time.Now().Add(7*24*time.Hour + time.Minute) })
	defer db.SetClock(nil)
	c.Fork().Post("/api/workspaces/invitation/join", map[string]any{"token": token, "password": authtest.Password, "name": "x"}).Want(http.StatusNotFound)
	got := states(c, a.ID)
	want := []string{"late@example.com=expired", "deputy@example.com=expired", "revoked@example.com=expired", "revoked@example.com=revoked", "seller@example.com=expired", ou.Email + "=accepted", "new@example.com=accepted"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the invitations are\n%v, want\n%v", got, want)
	}
}

// Ownership moves only by a transfer: the member becomes an owner and the
// owner an administrator, at once; after it, the old owner can be removed.
func TestOwnershipTransfer(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	members := "/api/workspaces/" + id(a.ID) + "/members"
	heir, hu := joined(t, c, a.ID, "member")
	admin, _ := joined(t, c, a.ID, "administrator")
	var me struct {
		ID int64 `json:"id"`
	}
	c.Get("/api/auth/me").Want(http.StatusOK).JSON(&me)

	c.Delete(members + "/" + id(me.ID)).Want(http.StatusConflict)
	admin.Post("/api/workspaces/"+id(a.ID)+"/transfer", map[string]any{"user_id": hu.ID}).Want(http.StatusForbidden)
	heir.Post("/api/workspaces/"+id(a.ID)+"/transfer", map[string]any{"user_id": hu.ID}).Want(http.StatusForbidden)
	c.Post("/api/workspaces/"+id(a.ID)+"/transfer", map[string]any{"user_id": me.ID}).Want(http.StatusConflict)
	_, stranger := authtest.As(t, c, "viewer")
	c.Post("/api/workspaces/"+id(a.ID)+"/transfer", map[string]any{"user_id": stranger.ID}).Want(http.StatusNotFound)

	var after []workspaces.Member
	c.Post("/api/workspaces/"+id(a.ID)+"/transfer", map[string]any{"user_id": hu.ID}).Want(http.StatusOK).JSON(&after)
	roles := map[int64]string{}
	for _, m := range after {
		roles[m.UserID] = m.Role
	}
	if roles[hu.ID] != "owner" || roles[me.ID] != "administrator" {
		t.Fatalf("after the transfer %+v", after)
	}
	c.Post("/api/workspaces/"+id(a.ID)+"/transfer", map[string]any{"user_id": hu.ID}).Want(http.StatusForbidden)
	c.Delete(members + "/" + id(hu.ID)).Want(http.StatusForbidden)
	heir.Delete(members + "/" + id(me.ID)).Want(http.StatusNoContent)
	if l := mine(c); len(l) != 0 {
		t.Errorf("the old owner still has %+v", l)
	}
	heir.Patch("/api/workspaces/"+id(a.ID), map[string]any{"name": "Heir's"}).Want(http.StatusOK)
}

// An invitation is taken once, however many take it at once, and a race of
// accepting and revoking ends one way or the other, never both.
func TestInvitationRaces(t *testing.T) {
	c := start(t)
	a := owned(t, c)

	_, token := invite(t, c, a.ID, "racer@example.com", "member")
	codes := make(chan int, 8)
	for range 8 {
		go func() {
			codes <- c.Fork().Post("/api/workspaces/invitation/join", map[string]any{"token": token, "password": authtest.Password, "name": "r"}).Status
		}()
	}
	made := 0
	for range 8 {
		switch code := <-codes; code {
		case http.StatusCreated:
			made++
		case http.StatusNotFound, http.StatusConflict:
		default:
			t.Errorf("a racing join answered %d", code)
		}
	}
	var ms []workspaces.Member
	c.Get("/api/workspaces/" + id(a.ID) + "/members").Want(http.StatusOK).JSON(&ms)
	if made != 1 || len(ms) != 2 {
		t.Errorf("%d joins made it and Main has %d members, want 1 and 2", made, len(ms))
	}

	for range 6 {
		f, u := authtest.As(t, c, "viewer")
		inv, token := invite(t, c, a.ID, u.Email, "viewer")
		accepted, revoked := make(chan int, 1), make(chan int, 1)
		go func() {
			accepted <- f.Post("/api/workspaces/invitation/accept", map[string]any{"token": token}).Status
		}()
		go func() {
			revoked <- c.Delete("/api/workspaces/" + id(a.ID) + "/invitations/" + id(inv.ID)).Status
		}()
		ac, rc := <-accepted, <-revoked
		if rc != http.StatusNoContent || (ac != http.StatusOK && ac != http.StatusNotFound) {
			t.Fatalf("accept %d, revoke %d", ac, rc)
		}
		member := len(mine(f)) == 1
		var state string
		for _, s := range states(c, a.ID) {
			if strings.HasPrefix(s, u.Email+"=") {
				state = strings.TrimPrefix(s, u.Email+"=")
				break
			}
		}
		if member != (ac == http.StatusOK) || member != (state == "accepted") || !member && state != "revoked" {
			t.Errorf("accept answered %d, member %v, state %q", ac, member, state)
		}
	}
}

// A change of invitations or members is decided by the actor's role as it is
// when the change commits: an administrator demoted by a transfer or a role
// change committed just before is refused, and nothing is written.
func TestAuthorityIsReadWhereTheChangeCommits(t *testing.T) {
	c := start(t)
	a := owned(t, c)
	admin, au := joined(t, c, a.ID, "administrator")
	_, target := joined(t, c, a.ID, "viewer")
	_, outsider := authtest.As(t, c, "viewer")
	inv, _ := invite(t, c, a.ID, "pending@example.com", "viewer")
	db := data.For(c.App)
	demote := func() {
		if _, err := db.Exec(t.Context(), `UPDATE memberships SET role = 'member' WHERE workspace_id = ? AND user_id = ?`, a.ID, au.ID); err != nil {
			t.Error(err)
		}
	}
	promote := func() {
		if _, err := db.Exec(t.Context(), `UPDATE memberships SET role = 'administrator' WHERE workspace_id = ? AND user_id = ?`, a.ID, au.ID); err != nil {
			t.Fatal(err)
		}
	}
	ws := "/api/workspaces/" + id(a.ID)
	for name, send := range map[string]func() *warptest.Response{
		"invite":        func() *warptest.Response { return admin.Post(ws+"/invitations", map[string]any{"email": "late@example.com", "role": "viewer"}) },
		"revoke":        func() *warptest.Response { return admin.Delete(ws + "/invitations/" + id(inv.ID)) },
		"add_member":    func() *warptest.Response { return admin.Post(ws+"/members", map[string]any{"email": outsider.Email, "role": "viewer"}) },
		"update_member": func() *warptest.Response { return admin.Patch(ws+"/members/"+id(target.ID), map[string]any{"role": "member"}) },
		"remove_member": func() *warptest.Response { return admin.Delete(ws + "/members/" + id(target.ID)) },
	} {
		promote()
		clear := workspaces.SetBeforeWrite(demote)
		if r := send(); r.Status != http.StatusForbidden {
			t.Errorf("%s by an administrator demoted before it committed answered %d: %s", name, r.Status, r.Body)
		}
		clear()
	}
	got := strings.Join(states(c, a.ID), " ")
	if got != "pending@example.com=pending" {
		t.Errorf("the invitations are %s, want only the pending one", got)
	}
	var ms []workspaces.Member
	c.Get(ws + "/members").Want(http.StatusOK).JSON(&ms)
	for _, m := range ms {
		if m.UserID == target.ID && m.Role != "viewer" {
			t.Errorf("the target is %+v", m)
		}
	}
	if len(ms) != 3 {
		t.Errorf("members %+v", ms)
	}
}
