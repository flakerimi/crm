package workspaces

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/events"
)

type module struct {
	app         *warp.App
	db          *data.DB
	bus         *events.Bus
	workspaces  *data.Store[Workspace]
	memberships *data.Store[Membership]
	choices     *data.Store[Choice]
	invitations *data.Store[invitationRow]
	tokens      *data.Store[tokenRow]
	credentials *data.Store[credentialRow]
	webhooks    *data.Store[webhookRow]
	events      *data.Store[eventRow]
	deliveries  *data.Store[deliveryRow]
	audit       *data.Store[auditRow]
	worker      *worker
}

// Module returns the module, for app/modules.go to list before the four
// resources.
func Module() warp.Module { return &module{} }

func (m *module) Name() string { return "workspaces" }

// The routes' inputs.
type (
	nameInput struct {
		Name string `json:"name" warp:"required,max=120"`
	}
	renameInput struct {
		ID   int64  `path:"id"`
		Name string `json:"name" warp:"required,max=120"`
	}
	addInput struct {
		ID    int64  `path:"id"`
		Email string `json:"email" warp:"required,email"`
		Role  string `json:"role" warp:"required,enum=owner|administrator|member|viewer"`
	}
	roleInput struct {
		ID     int64  `path:"id"`
		UserID int64  `path:"user_id"`
		Role   string `json:"role" warp:"required,enum=owner|administrator|member|viewer"`
	}
	memberInput struct {
		ID     int64 `path:"id"`
		UserID int64 `path:"user_id"`
	}
)

// Register keeps the three tables, takes /w/<id> off every request's path,
// and adds the routes of docs/workspaces.md. Every route is guarded by
// workspaces:read, which every role of the app has: the role in the
// workspace decides the rest.
func (m *module) Register(app *warp.App) error {
	m.app = app
	m.db = data.For(app)
	m.bus = events.For(app)
	m.workspaces = data.NewStore[Workspace](m.db, "workspaces")
	m.memberships = data.NewStore[Membership](m.db, "memberships")
	m.choices = data.NewStore[Choice](m.db, "workspace_choices")
	app.WrapAll(stripPrefix)
	app.Wrap(m.memberGate)

	in := guard(m.db, "workspaces:read", false)
	warp.Get(app, "/workspaces", m.list, warp.Name("list"), in)
	warp.Post(app, "/workspaces", m.create, warp.Name("create"), in)
	warp.Get(app, "/workspaces/current", m.current, warp.Name("current"), in)
	warp.Post(app, "/workspaces/{id}/select", m.choose, warp.Name("select"), warp.Status(http.StatusOK), in)
	warp.Patch(app, "/workspaces/{id}", m.rename, warp.Name("update"), in)
	warp.Get(app, "/workspaces/{id}/members", m.members, warp.Name("members"), in)
	warp.Post(app, "/workspaces/{id}/members", m.addMember, warp.Name("add_member"), in)
	warp.Patch(app, "/workspaces/{id}/members/{user_id}", m.updateMember, warp.Name("update_member"), in)
	warp.Delete(app, "/workspaces/{id}/members/{user_id}", m.removeMember, warp.Name("remove_member"), in)
	app.Handle("GET /workspaces/live", http.HandlerFunc(m.live), warp.Name("live"), warp.Streaming())
	app.Handle("GET /v1/workspaces/live", http.HandlerFunc(m.live), warp.Name("live_v1"), warp.Streaming())

	m.invitationRoutes(app)
	m.tokenRoutes(app)
	m.credentialRoutes(app)
	m.webhookRoutes(app)
	m.bus.On("users.created", m.firstOwner)
	return nil
}

// views lists the workspaces account u belongs to, by id, and marks the one
// a new tab opens on.
func (m *module) views(ctx context.Context, u int64) ([]View, error) {
	out := []View{}
	rows, err := m.db.Query(ctx, `SELECT w.id, w.name, m.role FROM memberships m JOIN workspaces w ON w.id = m.workspace_id WHERE m.user_id = ? ORDER BY w.id`, u)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v View
		if err := rows.Scan(&v.ID, &v.Name, &v.Role); err != nil {
			return out, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	var chosen int64
	err = m.db.QueryRow(ctx, `SELECT workspace_id FROM workspace_choices WHERE user_id = ?`, u).Scan(&chosen)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	at := 0
	for i, v := range out {
		if v.ID == chosen {
			at = i
		}
	}
	out[at].Current = true
	return out, nil
}

func (m *module) list(ctx context.Context, _ warp.None) ([]View, error) {
	return m.views(ctx, user(ctx).ID)
}

func (m *module) current(ctx context.Context, _ warp.None) (View, error) {
	l, err := m.views(ctx, user(ctx).ID)
	if err != nil {
		return View{}, err
	}
	for _, v := range l {
		if v.Current {
			return v, nil
		}
	}
	return View{}, warp.Forbidden(notYours)
}

// view is workspace ws as account u sees it.
func (m *module) view(ctx context.Context, u, ws int64) (View, error) {
	l, err := m.views(ctx, u)
	if err != nil {
		return View{}, err
	}
	for _, v := range l {
		if v.ID == ws {
			return v, nil
		}
	}
	return View{}, warp.Forbidden(notYours)
}

// create makes a workspace, for an app-wide owner or administrator, who owns it.
func (m *module) create(ctx context.Context, in nameInput) (View, error) {
	if err := signedIn(ctx); err != nil {
		return View{}, err
	}
	u := user(ctx)
	if u.Role != "owner" && u.Role != "administrator" {
		return View{}, warp.Forbidden("Only the app's owners and administrators make workspaces.")
	}
	w := Workspace{Name: strings.TrimSpace(in.Name)}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		if err := m.workspaces.Create(ctx, &w); err != nil {
			return err
		}
		return m.memberships.Create(ctx, &Membership{WorkspaceID: w.ID, UserID: u.ID, Role: "owner"})
	})
	if err != nil {
		return View{}, err
	}
	return m.view(ctx, u.ID, w.ID)
}

// choose makes ws the workspace a new tab of the account opens on.
func (m *module) choose(ctx context.Context, in data.ID) (View, error) {
	if err := signedIn(ctx); err != nil {
		return View{}, err
	}
	u := user(ctx)
	if _, err := needIn(ctx, m.db, u, in.ID, "viewer"); err != nil {
		return View{}, err
	}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		c, ok, err := m.choices.First(ctx, "user_id", u.ID)
		if err != nil {
			return err
		}
		if !ok {
			return m.choices.Create(ctx, &Choice{UserID: u.ID, WorkspaceID: in.ID})
		}
		c.WorkspaceID = in.ID
		_, err = m.choices.Update(ctx, c.ID, &c, []string{"workspace_id"})
		return err
	})
	if err != nil {
		return View{}, err
	}
	return m.view(ctx, u.ID, in.ID)
}

func (m *module) rename(ctx context.Context, in renameInput) (View, error) {
	if err := signedIn(ctx); err != nil {
		return View{}, err
	}
	u := user(ctx)
	if _, err := needIn(ctx, m.db, u, in.ID, "administrator"); err != nil {
		return View{}, err
	}
	w := Workspace{Name: strings.TrimSpace(in.Name)}
	if _, err := m.workspaces.Update(ctx, in.ID, &w, []string{"name"}); err != nil {
		return View{}, err
	}
	return m.view(ctx, u.ID, in.ID)
}

// memberOf is user's membership of workspace ws, or a 404.
func (m *module) memberOf(ctx context.Context, ws, userID int64) (Member, error) {
	var mb Member
	err := m.db.QueryRow(ctx, `SELECT m.user_id, u.email, COALESCE(u.name, ''), m.role FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.workspace_id = ? AND m.user_id = ?`, ws, userID).Scan(&mb.UserID, &mb.Email, &mb.Name, &mb.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return mb, warp.NotFound("No member of this workspace has id " + strconv.FormatInt(userID, 10) + ".")
	}
	return mb, err
}

func (m *module) members(ctx context.Context, in data.ID) ([]Member, error) {
	out := []Member{}
	if _, err := needIn(ctx, m.db, user(ctx), in.ID, "viewer"); err != nil {
		return out, err
	}
	rows, err := m.db.Query(ctx, `SELECT m.user_id, u.email, COALESCE(u.name, ''), m.role FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.workspace_id = ? ORDER BY u.email`, in.ID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var mb Member
		if err := rows.Scan(&mb.UserID, &mb.Email, &mb.Name, &mb.Role); err != nil {
			return out, err
		}
		out = append(out, mb)
	}
	return out, rows.Err()
}

// mayGive reports whether a member of role actor may give or take role.
func mayGive(actor, role string) error {
	if rank(role) > rank("member") && actor != "owner" {
		return warp.Forbidden(onlyOwners)
	}
	return nil
}

func (m *module) addMember(ctx context.Context, in addInput) (Member, error) {
	if err := signedIn(ctx); err != nil {
		return Member{}, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	if _, err := needIn(ctx, m.db, user(ctx), in.ID, "administrator"); err != nil {
		return Member{}, err // a non-member learns nothing of the address
	}
	var target int64
	err := m.db.QueryRow(ctx, `SELECT id FROM users WHERE LOWER(email) = LOWER(?)`, strings.TrimSpace(in.Email)).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, warp.Invalid(map[string]string{"email": "This address has no account yet; invite it first."})
	}
	if err != nil {
		return Member{}, err
	}
	err = m.db.Tx(ctx, func(ctx context.Context) error {
		if _, err := m.authority(ctx, in.ID, in.Role); err != nil {
			return err
		}
		if have, err := roleIn(ctx, m.db, in.ID, target); err != nil {
			return err
		} else if have != "" {
			return warp.Conflict("This account is a member of this workspace already.")
		}
		return m.memberships.Create(ctx, &Membership{WorkspaceID: in.ID, UserID: target, Role: in.Role})
	})
	if err != nil {
		return Member{}, err
	}
	return m.memberOf(ctx, in.ID, target)
}

// owners counts the owners of workspace ws.
func (m *module) owners(ctx context.Context, ws int64) (int, error) {
	var n int
	err := m.db.QueryRow(ctx, `SELECT COUNT(*) FROM memberships WHERE workspace_id = ? AND role = 'owner'`, ws).Scan(&n)
	return n, err
}

// lastOwner refuses to leave workspace ws without an owner when target, of
// role had, stops being one.
func (m *module) lastOwner(ctx context.Context, ws int64, had string) error {
	if had != "owner" {
		return nil
	}
	n, err := m.owners(ctx, ws)
	if err != nil {
		return err
	}
	if n <= 1 {
		return warp.Conflict("A workspace keeps at least one owner.")
	}
	return nil
}

func (m *module) updateMember(ctx context.Context, in roleInput) (Member, error) {
	if err := signedIn(ctx); err != nil {
		return Member{}, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		a, err := m.authority(ctx, in.ID, in.Role)
		if err != nil {
			return err
		}
		t, err := m.memberOf(ctx, in.ID, in.UserID)
		if err != nil {
			return err
		}
		if in.UserID == a.User.ID {
			return warp.Conflict("No one changes their own role.")
		}
		if err := mayGive(a.Role, t.Role); err != nil {
			return err
		}
		if in.Role != "owner" {
			if err := m.lastOwner(ctx, in.ID, t.Role); err != nil {
				return err
			}
		}
		_, err = m.db.Exec(ctx, `UPDATE memberships SET role = ?, updated_at = ? WHERE workspace_id = ? AND user_id = ?`, in.Role, m.db.Now().UTC().Format(storedTime), in.ID, in.UserID)
		return err
	})
	if err != nil {
		return Member{}, err
	}
	return m.memberOf(ctx, in.ID, in.UserID)
}

func (m *module) removeMember(ctx context.Context, in memberInput) (warp.None, error) {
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
		t, err := m.memberOf(ctx, in.ID, in.UserID)
		if err != nil {
			return err
		}
		if in.UserID == a.User.ID {
			return warp.Conflict("No one removes themselves from a workspace.")
		}
		if err := mayGive(a.Role, t.Role); err != nil {
			return err
		}
		if err := m.lastOwner(ctx, in.ID, t.Role); err != nil {
			return err
		}
		if _, err := m.db.Exec(ctx, `DELETE FROM memberships WHERE workspace_id = ? AND user_id = ?`, in.ID, in.UserID); err != nil {
			return err
		}
		_, err = m.db.Exec(ctx, `DELETE FROM workspace_choices WHERE user_id = ? AND workspace_id = ?`, in.UserID, in.ID)
		return err
	})
	return warp.None{}, err
}

// beforeWrite, when a test sets it, runs before a change of invitations or
// members opens its transaction (export_test.go).
var beforeWrite func()

// storedTime is how the store writes a time, so a row written here reads back.
const storedTime = "2006-01-02T15:04:05.000000000Z"

// heartbeat is how often a live stream is pinged, and its member checked.
var heartbeat = 25 * time.Second

// live streams the changes of workspace ?workspace=<id> to a member of it, as
// server-sent events, until the member is removed or goes.
func (m *module) live(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	who, err := resolve(ctx, m.db, r, "workspaces:read")
	if err != nil {
		warp.WriteError(w, r, err)
		return
	}
	var ws int64
	if q := r.URL.Query().Get("workspace"); q != "" || who.cred == nil {
		ws, err = strconv.ParseInt(q, 10, 64)
		if err != nil || ws <= 0 {
			warp.WriteError(w, r, warp.BadRequest("Say which workspace to stream: add ?workspace=<id>."))
			return
		}
	}
	// allowed is what the caller may still stream: for a credential, its
	// own workspace and the resources it may read; for a person, a
	// workspace it is a member of.
	allowed := func(who caller) error {
		if who.cred != nil {
			if ws != 0 && ws != who.cred.WorkspaceID {
				return warp.Forbidden(notYours)
			}
			return nil
		}
		_, err := needIn(ctx, m.db, who.user, ws, "viewer")
		return err
	}
	if err := allowed(who); err != nil {
		warp.WriteError(w, r, err)
		return
	}
	if who.cred != nil {
		ws = who.cred.WorkspaceID
	}
	ch, unsub := m.bus.Subscribe([]string{"crm"})
	defer unsub()

	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(s string) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.WriteString(w, s); err != nil {
			return false
		}
		if err := rc.Flush(); err != nil {
			return false
		}
		_ = rc.SetWriteDeadline(time.Time{})
		return true
	}
	if !write("retry: 3000\nevent: ready\ndata: {}\n\n") {
		return
	}
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			var c Change
			if e.Name != changed || json.Unmarshal(e.Data, &c) != nil || c.WorkspaceID != ws || who.cred != nil && !who.cred.may(c.Resource+":read") {
				continue
			}
			raw, _ := json.Marshal(c)
			if !write("event: change\ndata: " + string(raw) + "\n\n") {
				return
			}
		case <-tick.C:
			again, err := resolve(ctx, m.db, r, "workspaces:read")
			if err != nil || allowed(again) != nil {
				return
			}
			who = again
			if !write(": ping\n\n") {
				return
			}
		}
	}
}

// The upgrade's marker: once it is written, the backfill of memberships
// never runs again.
const marker = "workspaces-1"

// Start upgrades a CRM from before workspaces, as docs/workspaces.md says:
// once, Main and a membership for every account then; at every start,
// records with no workspace into Main, the workspace the marker names.
func (m *module) Start(ctx context.Context) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS crm_migrations (name TEXT PRIMARY KEY, workspace_id INTEGER NOT NULL, done_at TEXT NOT NULL)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS memberships_workspace_user ON memberships (workspace_id, user_id)`,
	} {
		if _, err := m.db.Exec(ctx, q); err != nil {
			return err
		}
	}
	main, err := m.main(ctx)
	if err != nil {
		return err
	}
	if main == 0 {
		err := m.db.Tx(ctx, func(ctx context.Context) error {
			w := Workspace{Name: "Main"}
			if err := m.workspaces.Create(ctx, &w); err != nil {
				return err
			}
			rows, err := m.db.Query(ctx, `SELECT id, role FROM users ORDER BY id`)
			if err != nil {
				return err
			}
			type account struct {
				id   int64
				role string
			}
			var accounts []account
			for rows.Next() {
				var a account
				if err := rows.Scan(&a.id, &a.role); err != nil {
					rows.Close()
					return err
				}
				accounts = append(accounts, a)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			for _, a := range accounts {
				if rank(a.role) == 0 {
					a.role = "viewer"
				}
				if err := m.memberships.Create(ctx, &Membership{WorkspaceID: w.ID, UserID: a.id, Role: a.role}); err != nil {
					return err
				}
			}
			_, err = m.db.Exec(ctx, `INSERT INTO crm_migrations (name, workspace_id, done_at) VALUES (?, ?, ?)`, marker, w.ID, m.db.Now().UTC().Format(storedTime))
			main = w.ID
			return err
		})
		if err != nil {
			return err
		}
		slog.Info("workspaces: the records and accounts are in the workspace Main now", "workspace", main)
	}
	for _, t := range []string{"companies", "contacts", "deals", "activities"} {
		if _, err := m.db.Exec(ctx, `UPDATE `+t+` SET workspace_id = ? WHERE workspace_id IS NULL OR workspace_id = 0`, main); err != nil {
			return err
		}
		if _, err := m.db.Exec(ctx, `CREATE INDEX IF NOT EXISTS `+t+`_workspace ON `+t+` (workspace_id)`); err != nil {
			return err
		}
	}
	if _, err := m.db.Exec(ctx, `CREATE INDEX IF NOT EXISTS webhook_deliveries_due ON webhook_deliveries (state, next_at)`); err != nil {
		return err
	}
	if m.worker == nil {
		m.worker = startWorker(m.db)
	}
	return nil
}

// Stop ends the webhooks' worker; what it had not sent stays in the queue
// for the next start.
func (m *module) Stop(context.Context) error {
	if m.worker != nil {
		m.worker.Stop()
		m.worker = nil
	}
	return nil
}

// main is the workspace the upgrade made, or 0 before it ran.
func (m *module) main(ctx context.Context) (int64, error) {
	var id int64
	err := m.db.QueryRow(ctx, `SELECT workspace_id FROM crm_migrations WHERE name = ?`, marker).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// firstOwner makes the app's first owner, made at setup on a new install,
// the owner of Main while no workspace has any member.
func (m *module) firstOwner(ctx context.Context, e events.Event) {
	var p struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal(e.Data, &p) != nil || p.ID == 0 {
		return
	}
	err := m.db.Tx(ctx, func(ctx context.Context) error {
		var role string
		if err := m.db.QueryRow(ctx, `SELECT role FROM users WHERE id = ?`, p.ID).Scan(&role); err != nil || role != "owner" {
			return err
		}
		var n int
		if err := m.db.QueryRow(ctx, `SELECT COUNT(*) FROM memberships`).Scan(&n); err != nil || n > 0 {
			return err
		}
		main, err := m.main(ctx)
		if err != nil || main == 0 {
			return err
		}
		return m.memberships.Create(ctx, &Membership{WorkspaceID: main, UserID: p.ID, Role: "owner"})
	})
	if err != nil {
		slog.Error("workspaces: the first owner could not be made Main's owner", "user", p.ID, "err", err)
	}
}
