package workspaces

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/mail"
)

// invitationRow is an invitation as the table keeps it: the token only as
// its hash. No route answers it; each answers an WorkspaceInvitation.
type invitationRow struct {
	data.Record
	WorkspaceID int64      `json:"workspace_id" data:"filter"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	TokenHash   string     `json:"token_hash" warp:"unique"`
	InvitedBy   int64      `json:"invited_by"`
	ExpiresAt   time.Time  `json:"expires_at"`
	AcceptedAt  *time.Time `json:"accepted_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
}

// WorkspaceInvitation is an invitation as an administrator of its workspace sees it.
type WorkspaceInvitation struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	InvitedBy string    `json:"invited_by"`
	ExpiresAt time.Time `json:"expires_at"`
	State     string    `json:"state"`
}

// InvitationView is what a link's holder is told of its invitation.
type InvitationView struct {
	Workspace  string `json:"workspace"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	HasAccount bool   `json:"has_account"`
}

// The inputs of the invitation routes.
type (
	inviteInput struct {
		ID    int64  `path:"id"`
		Email string `json:"email" warp:"required,email,max=254"`
		Role  string `json:"role" warp:"required,enum=owner|administrator|member|viewer"`
	}
	invitationID struct {
		ID           int64 `path:"id"`
		InvitationID int64 `path:"invitation_id"`
	}
	tokenInput struct {
		Token string `json:"token" warp:"required,max=200"`
	}
	joinInput struct {
		Token    string `json:"token" warp:"required,max=200"`
		Password string `json:"password" warp:"required"`
		Name     string `json:"name" warp:"max=120"`
	}
	transferInput struct {
		ID     int64 `path:"id"`
		UserID int64 `json:"user_id" warp:"required"`
	}
)

// invitationTTL is how long an invitation's link works.
const invitationTTL = 7 * 24 * time.Hour

const (
	deadLink   = "This invitation link does not work any more; ask for a new one."
	notForYou  = "This invitation is for another address."
	hasAccount = "This address has an account; sign in and accept."
)

// invitationRoutes adds the routes of docs/workspaces.md's Invitations and
// Ownership transfer.
func (m *module) invitationRoutes(app *warp.App) {
	m.invitations = data.NewStore[invitationRow](m.db, "workspace_invitations")
	in := guard(m.db, "workspaces:read", false)
	warp.Get(app, "/workspaces/{id}/invitations", m.listInvitations, warp.Name("invitations"), in)
	warp.Post(app, "/workspaces/{id}/invitations", m.invite, warp.Name("invite"), in)
	warp.Delete(app, "/workspaces/{id}/invitations/{invitation_id}", m.revoke, warp.Name("revoke_invitation"), in)
	warp.Post(app, "/workspaces/invitation", m.lookup, warp.Name("invitation"), warp.Status(200))
	warp.Post(app, "/workspaces/invitation/accept", m.accept, warp.Name("accept"), warp.Status(200), in)
	warp.Post(app, "/workspaces/invitation/join", m.join, warp.Name("accept_new"))
	warp.Post(app, "/workspaces/{id}/transfer", m.transfer, warp.Name("transfer"), warp.Status(200), in)
}

// authority is the caller's access to change the invitations or members of
// workspace ws, giving or taking role (none when ""): an administrator or an
// owner, and an owner for a role above member. Call it inside the change's
// transaction, which SQLite begins IMMEDIATE, so the role it reads is the
// one in force when the change commits: a demotion or a transfer committed
// before is seen, and none can commit between the check and the write.
func (m *module) authority(ctx context.Context, ws int64, role string) (Access, error) {
	a, err := needIn(ctx, m.db, user(ctx), ws, "administrator")
	if err != nil {
		return a, err
	}
	return a, mayGive(a.Role, role)
}

// hashOf is the hash a token is kept as.
func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normal(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// state is what an invitation is at now.
func state(r invitationRow, now time.Time) string {
	switch {
	case r.AcceptedAt != nil:
		return "accepted"
	case r.RevokedAt != nil:
		return "revoked"
	case !now.Before(r.ExpiresAt):
		return "expired"
	}
	return "pending"
}

func (m *module) listInvitations(ctx context.Context, in data.ID) ([]WorkspaceInvitation, error) {
	out := []WorkspaceInvitation{}
	if err := signedIn(ctx); err != nil {
		return out, err
	}
	if _, err := needIn(ctx, m.db, user(ctx), in.ID, "administrator"); err != nil {
		return out, err
	}
	rows, err := m.db.Query(ctx, `SELECT i.id, COALESCE(u.email, '') FROM workspace_invitations i LEFT JOIN users u ON u.id = i.invited_by WHERE i.workspace_id = ? ORDER BY i.id DESC`, in.ID)
	if err != nil {
		return out, err
	}
	type entry struct {
		id int64
		by string
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.by); err != nil {
			rows.Close()
			return out, err
		}
		entries = append(entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	now := m.db.Now()
	for _, e := range entries {
		r, err := m.invitations.Get(ctx, e.id)
		if err != nil {
			return out, err
		}
		out = append(out, WorkspaceInvitation{ID: r.ID, Email: r.Email, Role: r.Role, InvitedBy: e.by, ExpiresAt: r.ExpiresAt, State: state(r, now)})
	}
	return out, nil
}

func (m *module) invite(ctx context.Context, in inviteInput) (WorkspaceInvitation, error) {
	if err := signedIn(ctx); err != nil {
		return WorkspaceInvitation{}, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	email := normal(in.Email)
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return WorkspaceInvitation{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	var r invitationRow
	var workspace string
	var a Access
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		var err error
		if a, err = m.authority(ctx, in.ID, in.Role); err != nil {
			return err
		}
		var n int
		if err := m.db.QueryRow(ctx, `SELECT COUNT(*) FROM memberships ms JOIN users u ON u.id = ms.user_id WHERE ms.workspace_id = ? AND LOWER(u.email) = ?`, in.ID, email).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return warp.Conflict("This address is a member of this workspace already.")
		}
		now := m.db.Now()
		if err := m.db.QueryRow(ctx, `SELECT COUNT(*) FROM workspace_invitations WHERE workspace_id = ? AND email = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, in.ID, email, now.UTC().Format(storedTime)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return warp.Conflict("This address has a pending invitation to this workspace; revoke it to send another.")
		}
		if err := m.db.QueryRow(ctx, `SELECT name FROM workspaces WHERE id = ?`, in.ID).Scan(&workspace); err != nil {
			return err
		}
		r = invitationRow{WorkspaceID: in.ID, Email: email, Role: in.Role, TokenHash: hashOf(token), InvitedBy: a.User.ID, ExpiresAt: now.Add(invitationTTL)}
		if err := m.invitations.Create(ctx, &r); err != nil {
			return err
		}
		link := strings.TrimRight(m.app.Config().URL, "/") + "/invitation#token=" + token
		return mail.For(m.app).Send(ctx, mail.Message{
			To:      email,
			Subject: fmt.Sprintf("Join %s on the CRM", workspace),
			Text: fmt.Sprintf("%s invites you to the workspace %s as %s.\n\nOpen this link to join it:\n\n%s\n\nThe link works once, for 7 days. If you did not expect this invitation, you can ignore this mail.\n",
				a.User.Email, workspace, in.Role, link),
		})
	})
	if err != nil {
		return WorkspaceInvitation{}, err
	}
	return WorkspaceInvitation{ID: r.ID, Email: r.Email, Role: r.Role, InvitedBy: a.User.Email, ExpiresAt: r.ExpiresAt, State: "pending"}, nil
}

func (m *module) revoke(ctx context.Context, in invitationID) (warp.None, error) {
	if err := signedIn(ctx); err != nil {
		return warp.None{}, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		if _, err := m.authority(ctx, in.ID, ""); err != nil {
			return err
		}
		r, err := m.invitations.Get(ctx, in.InvitationID)
		if err != nil || r.WorkspaceID != in.ID {
			return warp.NotFound(fmt.Sprintf("No invitation of this workspace has id %d.", in.InvitationID))
		}
		if _, err := m.authority(ctx, in.ID, r.Role); err != nil {
			return err
		}
		_, err = m.db.Exec(ctx, `UPDATE workspace_invitations SET revoked_at = ?, updated_at = ? WHERE id = ? AND accepted_at IS NULL AND revoked_at IS NULL`,
			m.db.Now().UTC().Format(storedTime), m.db.Now().UTC().Format(storedTime), r.ID)
		return err
	})
	return warp.None{}, err
}

// pending is the invitation of token while it can still be taken, or a 404
// that says the same of every token that cannot.
func (m *module) pending(ctx context.Context, token string) (invitationRow, error) {
	r, ok, err := m.invitations.First(ctx, "token_hash", hashOf(token))
	if err != nil {
		return r, err
	}
	if !ok || state(r, m.db.Now()) != "pending" {
		return invitationRow{}, warp.NotFound(deadLink)
	}
	return r, nil
}

// claim marks invitation r taken, in the caller's transaction, when no one
// took or revoked it first; otherwise it is the dead link's 404.
func (m *module) claim(ctx context.Context, r invitationRow) error {
	now := m.db.Now().UTC().Format(storedTime)
	res, err := m.db.Exec(ctx, `UPDATE workspace_invitations SET accepted_at = ?, updated_at = ? WHERE id = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, now, now, r.ID, now)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return warp.NotFound(deadLink)
	}
	return nil
}

// accountOf is the id of the account with email, or 0.
func (m *module) accountOf(ctx context.Context, email string) (int64, error) {
	var id int64
	err := m.db.QueryRow(ctx, `SELECT id FROM users WHERE LOWER(email) = ?`, normal(email)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (m *module) lookup(ctx context.Context, in tokenInput) (InvitationView, error) {
	r, err := m.pending(ctx, in.Token)
	if err != nil {
		return InvitationView{}, err
	}
	v := InvitationView{Email: r.Email, Role: r.Role}
	if err := m.db.QueryRow(ctx, `SELECT name FROM workspaces WHERE id = ?`, r.WorkspaceID).Scan(&v.Workspace); err != nil {
		return InvitationView{}, err
	}
	account, err := m.accountOf(ctx, r.Email)
	v.HasAccount = account != 0
	return v, err
}

// enter gives account the invitation's membership, in the caller's
// transaction.
func (m *module) enter(ctx context.Context, r invitationRow, account int64) error {
	have, err := roleIn(ctx, m.db, r.WorkspaceID, account)
	if err != nil {
		return err
	}
	if have != "" {
		return warp.Conflict("This account is a member of this workspace already.")
	}
	return m.memberships.Create(ctx, &Membership{WorkspaceID: r.WorkspaceID, UserID: account, Role: r.Role})
}

func (m *module) accept(ctx context.Context, in tokenInput) (View, error) {
	if err := signedIn(ctx); err != nil {
		return View{}, err
	}
	u := user(ctx)
	var ws int64
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		r, err := m.pending(ctx, in.Token)
		if err != nil {
			return err
		}
		if normal(u.Email) != r.Email {
			return warp.Forbidden(notForYou)
		}
		if err := m.claim(ctx, r); err != nil {
			return err
		}
		ws = r.WorkspaceID
		return m.enter(ctx, r, u.ID)
	})
	if err != nil {
		return View{}, err
	}
	return m.view(ctx, u.ID, ws)
}

func (m *module) join(ctx context.Context, in joinInput) (View, error) {
	var ws, account int64
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		r, err := m.pending(ctx, in.Token)
		if err != nil {
			return err
		}
		if id, err := m.accountOf(ctx, r.Email); err != nil {
			return err
		} else if id != 0 {
			return warp.Conflict(hasAccount)
		}
		if err := m.claim(ctx, r); err != nil {
			return err
		}
		u, err := auth.AddUser(ctx, m.app, r.Email, in.Password, "viewer")
		if err != nil {
			return err
		}
		if name := strings.TrimSpace(in.Name); name != "" {
			if _, err := m.db.Exec(ctx, `UPDATE users SET name = ? WHERE id = ?`, name, u.ID); err != nil {
				return err
			}
		}
		ws, account = r.WorkspaceID, u.ID
		return m.enter(ctx, r, u.ID)
	})
	if err != nil {
		return View{}, err
	}
	return m.view(ctx, account, ws)
}

// transfer makes member in.UserID an owner and the calling owner an
// administrator, in one transaction.
func (m *module) transfer(ctx context.Context, in transferInput) ([]Member, error) {
	if err := signedIn(ctx); err != nil {
		return []Member{}, err
	}
	a, err := needIn(ctx, m.db, user(ctx), in.ID, "owner")
	if err != nil {
		return []Member{}, err
	}
	if in.UserID == a.User.ID {
		return []Member{}, warp.Conflict("Transfer ownership to another member.")
	}
	err = m.db.Tx(ctx, func(ctx context.Context) error {
		if _, err := m.memberOf(ctx, in.ID, in.UserID); err != nil {
			return err
		}
		if have, err := roleIn(ctx, m.db, in.ID, a.User.ID); err != nil {
			return err
		} else if have != "owner" {
			return warp.Forbidden(roleTooLow)
		}
		now := m.db.Now().UTC().Format(storedTime)
		for _, set := range []struct {
			user int64
			role string
		}{{in.UserID, "owner"}, {a.User.ID, "administrator"}} {
			if _, err := m.db.Exec(ctx, `UPDATE memberships SET role = ?, updated_at = ? WHERE workspace_id = ? AND user_id = ?`, set.role, now, in.ID, set.user); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return []Member{}, err
	}
	return m.members(ctx, data.ID{ID: in.ID})
}
