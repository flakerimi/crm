package workspaces

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"
)

// credentialRow is an integration credential as the table keeps it: the
// secret only as its hash, the actions as text joined by commas. No route
// answers it; each answers a Credential.
type credentialRow struct {
	data.Record
	WorkspaceID int64      `json:"workspace_id" data:"filter"`
	Name        string     `json:"name"`
	Actions     string     `json:"actions"`
	Prefix      string     `json:"prefix"`
	TokenHash   string     `json:"token_hash" warp:"unique"`
	CreatedBy   int64      `json:"created_by"`
	ExpiresAt   time.Time  `json:"expires_at"`
	SeenAt      *time.Time `json:"seen_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	RevokedBy   *int64     `json:"revoked_by"`
}

// Credential is an integration credential as its workspace's administrators
// see it, never with its secret.
type Credential struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	Actions   []string   `json:"actions"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	SeenAt    *time.Time `json:"seen_at"`
	RevokedBy string     `json:"revoked_by"`
	RevokedAt *time.Time `json:"revoked_at"`
	State     string     `json:"state"`
}

// NewCredential is a credential as create_credential answers it, the one
// time its secret is sent.
type NewCredential struct {
	Credential
	Secret string `json:"secret"`
}

type (
	credentialInput struct {
		ID      int64    `path:"id"`
		Name    string   `json:"name" warp:"required,max=60"`
		Actions []string `json:"actions"`
		Days    int      `json:"days" warp:"min=0,max=365"`
	}
	credentialID struct {
		ID           int64 `path:"id"`
		CredentialID int64 `path:"credential_id"`
	}
)

// The resources and actions a credential may be given.
var (
	credentialResources = []string{"companies", "contacts", "deals", "activities"}
	credentialActions   = []string{"read", "create", "update", "delete"}
)

func (m *module) credentialRoutes(app *warp.App) {
	m.credentials = data.NewStore[credentialRow](m.db, "integration_credentials")
	in := guard(m.db, "workspaces:read", false)
	warp.Get(app, "/workspaces/{id}/credentials", m.listCredentials, warp.Name("credentials"), in)
	warp.Post(app, "/workspaces/{id}/credentials", m.createCredential, warp.Name("create_credential"), in)
	warp.Delete(app, "/workspaces/{id}/credentials/{credential_id}", m.revokeCredential, warp.Name("revoke_credential"), in)
}

// may reports whether credential c was given perm, such as deals:read.
func (c *credentialRow) may(perm string) bool {
	return slices.Contains(strings.Split(c.Actions, ","), perm)
}

// credentialByHash is the working credential of hash, marked seen, or the
// 401 every credential that does not work gets.
func credentialByHash(ctx context.Context, db *data.DB, hash string) (credentialRow, error) {
	var c credentialRow
	var revoked, seen *string
	var created, expires string
	err := db.QueryRow(ctx, `SELECT id, workspace_id, name, actions, prefix, created_at, expires_at, revoked_at, seen_at FROM integration_credentials WHERE token_hash = ?`, hash).
		Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.Actions, &c.Prefix, &created, &expires, &revoked, &seen)
	if err != nil {
		return c, warp.Unauthorized(badCredential)
	}
	c.CreatedAt, c.ExpiresAt, c.RevokedAt, c.SeenAt = parsed(created), parsed(expires), parsedPtr(revoked), parsedPtr(seen)
	now := db.Now()
	if !alive(c.RevokedAt, c.ExpiresAt, now) {
		return c, warp.Unauthorized(badCredential)
	}
	if _, err := db.Exec(ctx, `UPDATE integration_credentials SET seen_at = ? WHERE id = ?`, now.UTC().Format(storedTime), c.ID); err != nil {
		return c, err
	}
	return c, nil
}

// checkActions refuses a list of actions that is empty, repeats one, or
// names one a credential cannot be given.
func checkActions(actions []string) error {
	if len(actions) == 0 {
		return warp.Invalid(map[string]string{"actions": "Give the credential at least one action, such as contacts:read."})
	}
	seen := map[string]bool{}
	for _, a := range actions {
		resource, action, _ := strings.Cut(a, ":")
		if !slices.Contains(credentialResources, resource) || !slices.Contains(credentialActions, action) {
			return warp.Invalid(map[string]string{"actions": fmt.Sprintf("%q is not an action; write <resource>:<action>, the resource one of companies, contacts, deals, activities and the action one of read, create, update, delete.", a)})
		}
		if seen[a] {
			return warp.Invalid(map[string]string{"actions": fmt.Sprintf("%s is given twice; give each action once.", a)})
		}
		seen[a] = true
	}
	return nil
}

func (m *module) listCredentials(ctx context.Context, in data.ID) ([]Credential, error) {
	out := []Credential{}
	if err := signedIn(ctx); err != nil {
		return out, err
	}
	if _, err := needIn(ctx, m.db, user(ctx), in.ID, "administrator"); err != nil {
		return out, err
	}
	rows, err := m.db.Query(ctx, `SELECT c.id, COALESCE(a.email, ''), COALESCE(b.email, '') FROM integration_credentials c LEFT JOIN users a ON a.id = c.created_by LEFT JOIN users b ON b.id = c.revoked_by WHERE c.workspace_id = ? ORDER BY c.id DESC`, in.ID)
	if err != nil {
		return out, err
	}
	type entry struct {
		id      int64
		by, end string
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.by, &e.end); err != nil {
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
		r, err := m.credentials.Get(ctx, e.id)
		if err != nil {
			return out, err
		}
		out = append(out, r.view(e.by, e.end, now))
	}
	return out, nil
}

func (r credentialRow) view(by, revokedBy string, now time.Time) Credential {
	return Credential{ID: r.ID, Name: r.Name, Prefix: r.Prefix, Actions: strings.Split(r.Actions, ","), CreatedBy: by, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, SeenAt: r.SeenAt, RevokedBy: revokedBy, RevokedAt: r.RevokedAt, State: stateOf(r.RevokedAt, r.ExpiresAt, now)}
}

func (m *module) createCredential(ctx context.Context, in credentialInput) (NewCredential, error) {
	if err := signedIn(ctx); err != nil {
		return NewCredential{}, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	secret, err := newSecret(credentialStart)
	if err != nil {
		return NewCredential{}, err
	}
	var out NewCredential
	err = m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		if err := checkActions(in.Actions); err != nil {
			return err
		}
		r := credentialRow{WorkspaceID: in.ID, Name: strings.TrimSpace(in.Name), Actions: strings.Join(in.Actions, ","), Prefix: secret[:12], TokenHash: hashOf(secret), CreatedBy: a.User.ID, ExpiresAt: lifeOf(m.db.Now(), in.Days)}
		if err := m.credentials.Create(ctx, &r); err != nil {
			return err
		}
		out = NewCredential{Credential: r.view(a.User.Email, "", m.db.Now()), Secret: secret}
		return record(ctx, m.db, in.ID, a.User.Email, "credential.created", fmt.Sprintf("credential %d %s (%s)", r.ID, r.Name, r.Prefix))
	})
	return out, err
}

// revokeCredential ends a credential of the workspace at once, keeping who
// ended it and when; ending one that ended already changes nothing.
func (m *module) revokeCredential(ctx context.Context, in credentialID) (warp.None, error) {
	if err := signedIn(ctx); err != nil {
		return warp.None{}, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, "")
		if err != nil {
			return err
		}
		var name, prefix string
		var revoked *string
		err = m.db.QueryRow(ctx, `SELECT name, prefix, revoked_at FROM integration_credentials WHERE id = ? AND workspace_id = ?`, in.CredentialID, in.ID).Scan(&name, &prefix, &revoked)
		if err != nil {
			return warp.NotFound(fmt.Sprintf("No credential of this workspace has id %d.", in.CredentialID))
		}
		if revoked != nil {
			return nil // revoked already: nothing changes, and nothing is recorded
		}
		if _, err := m.db.Exec(ctx, `UPDATE integration_credentials SET revoked_at = ?, revoked_by = ? WHERE id = ?`, m.db.Now().UTC().Format(storedTime), a.User.ID, in.CredentialID); err != nil {
			return err
		}
		return record(ctx, m.db, in.ID, a.User.Email, "credential.revoked", fmt.Sprintf("credential %d %s (%s)", in.CredentialID, name, prefix))
	})
	return warp.None{}, err
}
