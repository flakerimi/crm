package workspaces

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

// caller is who a request acts for: a person, signed in with a session, a
// user token or a Warp API key, or a workspace's integration credential
// (docs/api-v1.md).
type caller struct {
	user  auth.User      // the person; zero for a credential
	token *tokenRow      // the user token the person sent, if any
	cred  *credentialRow // the integration credential, if one was sent
	key   bool           // the person came with a Warp API key, not a session
}

type callerKey struct{}

// The prefixes that tell the CRM's own bearer tokens from Warp's keys.
const (
	userTokenStart  = "crmu_"
	credentialStart = "crmi_"
)

const (
	badToken      = "This token is not valid."
	badCredential = "This credential is not valid."
	credCannot    = "This credential cannot do that."
	readOnly      = "This token reads only."
	signedInOnly  = "Do this signed in, not with a token."
	keyCannot     = "This key's role does not allow this."
)

// warpKey reports whether Warp reads r as an API key: it does whenever the
// Authorization scheme is Bearer, in any case, and then never reads the
// session cookie (auth.Can).
func warpKey(r *http.Request) bool {
	h := r.Header.Get("Authorization")
	const s = "Bearer"
	return len(h) >= len(s) && strings.EqualFold(h[:len(s)], s) && (len(h) == len(s) || h[len(s)] == ' ')
}

// bearerOf is the token of an Authorization: Bearer header, or "".
func bearerOf(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// resolve reads the caller of r: a user token or a credential of the CRM's
// own, each looked up by its hash and refused (401) when unknown, revoked or
// expired, and a user token also when its account is gone; anything else is
// Warp's to decide, with permission perm, and a person Warp let in with a
// Bearer header came with a Warp API key, never a session.
func resolve(ctx context.Context, db *data.DB, r *http.Request, perm string) (caller, error) {
	b := bearerOf(r)
	switch {
	case strings.HasPrefix(b, userTokenStart):
		t, err := tokenByHash(ctx, db, hashOf(b))
		if err != nil {
			return caller{}, err
		}
		var u auth.User
		err = db.QueryRow(ctx, `SELECT id, email, COALESCE(name, ''), role FROM users WHERE id = ?`, t.UserID).Scan(&u.ID, &u.Email, &u.Name, &u.Role)
		if errors.Is(err, sql.ErrNoRows) {
			return caller{}, warp.Unauthorized(badToken)
		}
		if err != nil {
			return caller{}, err
		}
		return caller{user: u, token: &t}, nil
	case strings.HasPrefix(b, credentialStart):
		c, err := credentialByHash(ctx, db, hashOf(b))
		if err != nil {
			return caller{}, err
		}
		return caller{cred: &c}, nil
	}
	u, err := auth.Check(r, perm)
	if err != nil {
		return caller{}, err
	}
	return caller{user: u, key: warpKey(r)}, nil
}

// alive reports whether a token or credential that ends at expires and was
// revoked at revoked (nil when not) still works at now.
func alive(revoked *time.Time, expires, now time.Time) bool {
	return revoked == nil && now.Before(expires)
}

// guard is the route option of a route a person reaches with a session or
// a user token, and, when credentials is true, an integration credential
// too: it records perm for weft routes, resolves the caller (401 when it is
// no one) and keeps it for Need. A credential at a route that takes none is
// refused as Warp refuses a key it does not know.
func guard(db *data.DB, perm string, credentials bool) warp.RouteOption {
	return warp.Options(warp.Permission(perm), warp.With(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !credentials && strings.HasPrefix(bearerOf(r), credentialStart) {
				warp.WriteError(w, r, warp.Unauthorized(badCredential))
				return
			}
			c, err := resolve(r.Context(), db, r, perm)
			if err != nil {
				warp.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, c)))
		})
	}))
}

// Guard is guard for a route of another module that acts in a workspace and
// takes credentials, such as the deals' stats.
func Guard(app *warp.App, perm string) warp.RouteOption {
	return guard(data.For(app), perm, true)
}

// callerOf is the caller guard kept.
func callerOf(ctx context.Context) caller {
	if c, ok := ctx.Value(callerKey{}).(caller); ok {
		return c
	}
	u, _ := auth.UserOf(ctx)
	return caller{user: u}
}

// user is the person a request acts for.
func user(ctx context.Context) auth.User { return callerOf(ctx).user }

// signedIn refuses a request made with a user token, a credential or a Warp
// API key: the routes that change a workspace, its people, its credentials
// or tokens, and those that list invitations, credentials and tokens, take a
// session, so nothing made for a program mints another or reaches past its
// own limits.
func signedIn(ctx context.Context) error {
	if c := callerOf(ctx); c.token != nil || c.cred != nil || c.key {
		return warp.Forbidden(signedInOnly)
	}
	return nil
}
