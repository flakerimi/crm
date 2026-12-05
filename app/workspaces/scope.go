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
	sayWhich    = "Say which workspace: put /w/<id> in front of /api, or send X-Workspace."
	notYours    = "Choose a workspace you belong to."
	twoNamed    = "The request names two workspaces; name one."
	badHeader   = "X-Workspace is not a workspace's id; send a number such as 3."
	roleTooLow  = "Your role in this workspace does not allow this."
	onlyOwners  = "Only an owner appoints administrators and owners."
)

type prefixKey struct{}

// prefixed is /w/<id> in front of /api.
var prefixed = regexp.MustCompile(`^/w/([0-9]{1,18})(/api(?:/.*)?)$`)

// stripPrefix takes /w/<id> off the front of a request's path and keeps the
// id for Need, so the routes are the same with or without it. It is put
// around every request, outside the API's own routing.
func stripPrefix(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := prefixed.FindStringSubmatch(r.URL.Path)
		if m == nil {
			next.ServeHTTP(w, r)
			return
		}
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || id <= 0 {
			next.ServeHTTP(w, r)
			return
		}
		r2 := r.Clone(context.WithValue(r.Context(), prefixKey{}, id))
		r2.URL.Path = m[2]
		r2.URL.RawPath = ""
		r2.RequestURI = r2.URL.RequestURI()
		next.ServeHTTP(w, r2)
	})
}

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
		u, err := auth.Check(r, "workspaces:read")
		if err != nil {
			warp.WriteError(w, r, err)
			return
		}
		if _, err := needIn(r.Context(), m.db, u, ws, "viewer"); err != nil {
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

// Need is the request's access in the workspace it names, when the account's
// role there is at least role: a 400 when it names none, a 403 when the
// account is not a member or its role is lower. The route must be guarded by
// auth.Can, so the account is known.
func Need(ctx context.Context, db *data.DB, role string) (Access, error) {
	u, ok := auth.UserOf(ctx)
	if !ok {
		return Access{}, warp.Unauthorized("Sign in first.")
	}
	ws, err := named(ctx, warp.Request(ctx))
	if err != nil {
		return Access{}, err
	}
	if ws == 0 {
		return Access{}, warp.BadRequest(sayWhich)
	}
	return needIn(ctx, db, u, ws, role)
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
