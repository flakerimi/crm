package workspaces

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

// Access is what a request may do: its account, the workspace it names and
// the account's role there.
type Access struct {
	User      auth.User
	Workspace int64
	Role      string
}

// The answers of a request in no workspace, or in one not the account's.
const (
	sayWhich   = "Say which workspace: put /w/<id> in front of /api, or send X-Workspace."
	notYours   = "Choose a workspace you belong to."
	twoNamed   = "The request names two workspaces; name one."
	badHeader  = "X-Workspace is not a workspace's id; send a number such as 3."
	roleTooLow = "Your role in this workspace does not allow this."
	onlyOwners = "Only an owner appoints administrators and owners."
)

type prefixKey struct{}

// prefixed is /w/<id> in front of /api.
var prefixed = regexp.MustCompile(`^/w/([0-9]{1,18})(/api(?:/.*)?)$`)

// stripPrefix takes /w/<id> off the front of a request's path and keeps the
// id for Need, so the routes are the same with or without it. It is put
// around every request, outside the API's own routing.
func stripPrefix(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ctx := r.URL.Path, r.Context()
		if m := prefixed.FindStringSubmatch(path); m != nil {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && id > 0 {
				path, ctx = m[2], context.WithValue(ctx, prefixKey{}, id)
			}
		}
		// Version 1 is /api under /api/v1 (docs/api-v1.md), but for its live
		// stream, a route of its own so that it is marked as streaming.
		if path == v1 || strings.HasPrefix(path, v1+"/") {
			w.Header().Set("API-Version", "1")
			if path != v1Live {
				path = "/api" + strings.TrimPrefix(path, v1)
			}
		}
		if path == r.URL.Path {
			next.ServeHTTP(w, r)
			return
		}
		r2 := r.Clone(ctx)
		r2.URL.Path = path
		r2.URL.RawPath = ""
		r2.RequestURI = r2.URL.RequestURI()
		next.ServeHTTP(w, r2)
	})
}

// v1 is where version 1 of the API is, and v1Live its live stream.
const (
	v1     = "/api/v1"
	v1Live = "/api/v1/workspaces/live"
)

// memberGate lets a request with /w/<id> in front through only for a member
// of <id>: a request with no session is a 401 and one of another account a
// 403, whatever the route, so /w/<id>/api/auth/* is an account's own routes
// for a member alone (#232). The route's own guard then decides as it does
// unprefixed: a workspace role grants nothing more. Signing out is let
// through, so a removed member's tab can still end its session; unprefixed
// routes are untouched, for signing in and recovery. It runs inside auth's
// own wrap, which auth.Check needs.
func (m *module) memberGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, ok := r.Context().Value(prefixKey{}).(int64)
		if !ok || r.Method == http.MethodPost && (r.URL.Path == "/api/auth/logout" || r.URL.Path == "/api/auth/logout/everywhere") {
			next.ServeHTTP(w, r)
			return
		}
		c, err := resolve(r.Context(), m.db, r, "workspaces:read")
		if err != nil {
			warp.WriteError(w, r, err)
			return
		}
		if c.cred != nil {
			if c.cred.WorkspaceID != ws {
				warp.WriteError(w, r, warp.Forbidden(notYours))
				return
			}
		} else if _, err := needIn(r.Context(), m.db, c.user, ws, "viewer"); err != nil {
			warp.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// named is the workspace a request names, by its prefix or its header; 0 when
// it names none.
func named(ctx context.Context, r *http.Request) (int64, error) {
	fromPath, _ := ctx.Value(prefixKey{}).(int64)
	var fromHeader int64
	if r != nil {
		if h := strings.TrimSpace(r.Header.Get("X-Workspace")); h != "" {
			n, err := strconv.ParseInt(h, 10, 64)
			if err != nil || n <= 0 {
				return 0, warp.BadRequest(badHeader)
			}
			fromHeader = n
		}
	}
	switch {
	case fromPath != 0 && fromHeader != 0 && fromPath != fromHeader:
		return 0, warp.BadRequest(twoNamed)
	case fromPath != 0:
		return fromPath, nil
	}
	return fromHeader, nil
}

// roleIn is the account's role in workspace ws, or "" when it is not a
// member (or ws does not exist).
func roleIn(ctx context.Context, db *data.DB, ws, user int64) (string, error) {
	var role string
	err := db.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id = ? AND user_id = ?`, ws, user).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// Need is the request's access in the workspace it names, to do what perm
// (such as deals:read) names: for a person, whose role there must be at
// least role, and whose token, when it reads only, does nothing above
// viewer's; for an integration credential, in its own workspace, which must
// have been given perm. It is a 400 when a person names no workspace, a 403
// when the caller may not. The route must be guarded by guard or Guard.
func Need(ctx context.Context, db *data.DB, role, perm string) (Access, error) {
	c := callerOf(ctx)
	ws, err := named(ctx, warp.Request(ctx))
	if err != nil {
		return Access{}, err
	}
	if c.cred != nil {
		if ws != 0 && ws != c.cred.WorkspaceID {
			return Access{}, warp.Forbidden(notYours)
		}
		if !c.cred.may(perm) {
			return Access{}, warp.Forbidden(credCannot)
		}
		return Access{Workspace: c.cred.WorkspaceID, Role: "credential"}, nil
	}
	if c.user.ID == 0 {
		return Access{}, warp.Unauthorized("Sign in first.")
	}
	if ws == 0 {
		return Access{}, warp.BadRequest(sayWhich)
	}
	a, err := needIn(ctx, db, c.user, ws, role)
	if err != nil {
		return a, err
	}
	if c.token != nil && c.token.Access == "read" && rank(role) > rank("viewer") {
		return a, warp.Forbidden(readOnly)
	}
	// Warp gave a key's person the lower of the key's role and the app
	// role; that caps the action too, as the workspace role does.
	if c.key && rank(c.user.Role) < rank(role) {
		return a, warp.Forbidden(keyCannot)
	}
	return a, nil
}

// needIn is Need for workspace ws, named by the route itself.
func needIn(ctx context.Context, db *data.DB, u auth.User, ws int64, role string) (Access, error) {
	have, err := roleIn(ctx, db, ws, u.ID)
	if err != nil {
		return Access{}, err
	}
	if have == "" {
		return Access{}, warp.Forbidden(notYours)
	}
	if rank(have) < rank(role) {
		return Access{}, warp.Forbidden(roleTooLow)
	}
	return Access{User: u, Workspace: ws, Role: have}, nil
}
