package workspaces

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/events"
)

// Change is one committed change of a record, as a workspace's live stream
// sends it.
type Change struct {
	WorkspaceID int64  `json:"workspace_id"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	ID          int64  `json:"id"`
}

// changed is the event a Change travels in, on the topic crm, which no one
// asks /api/live for: only a workspace's stream reads it.
const changed = "crm.changed"

// Scoped is a model of the four resources: it embeds In.
type Scoped[T any] interface {
	*T
	workspace() *int64
}

// Table names a resource's table: its name, its record's word, and the
// column that names a record in a picker.
type Table struct {
	Name     string // companies
	Singular string // company
	Title    string // name
}

// patchInput is an update's input: the id from the path and the record.
type patchInput[T any] struct {
	ID   int64 `path:"id"`
	Body T     `body:"json"`
}

// Resource registers the six routes data.Resource would, with the same names
// and shapes, each acting in the workspace the request names: list and all
// hold its records alone, show, update and remove answer a record of another
// workspace as one that does not exist, create puts the record in it, and a
// relation to another workspace's record is a 422 on its field. Reading
// needs the role viewer, creating and changing member, removing
// administrator. Each route is guarded by <table>:read, which every role of
// the app has, so the account is known; the workspace's role decides.
func Resource[T any, P Scoped[T]](app *warp.App, path string, store *data.Store[T], t Table) {
	db := data.For(app)
	bus := events.For(app)
	read := guard(db, t.Name+":read", true)
	perm := func(action string) string { return t.Name + ":" + action }
	notFound := func(id int64) error { return warp.NotFound(fmt.Sprintf("No %s has id %d.", t.Singular, id)) }
	emit := func(ctx context.Context, ws int64, action string, id int64) {
		_ = bus.Emit(ctx, changed, Change{WorkspaceID: ws, Resource: t.Name, Action: action, ID: id})
	}
	// mine is the record id in the request's workspace, or a 404.
	mine := func(ctx context.Context, ws, id int64, lock bool) (T, error) {
		var v T
		var err error
		if lock {
			v, err = store.GetForUpdate(ctx, id)
		} else {
			v, err = store.Get(ctx, id)
		}
		if err != nil {
			return v, err
		}
		if *P(&v).workspace() != ws {
			var zero T
			return zero, notFound(id)
		}
		return v, nil
	}

	warp.Get(app, path, func(ctx context.Context, q data.Query) (data.List[T], error) {
		a, err := Need(ctx, db, "viewer", perm("read"))
		if err != nil {
			return data.List[T]{Items: []T{}}, err
		}
		filter := map[string]string{}
		for k, v := range q.Filter {
			filter[k] = v
		}
		filter["workspace_id"] = strconv.FormatInt(a.Workspace, 10)
		q.Filter = filter
		return store.List(ctx, q)
	}, read, warp.Name("list"))

	warp.Get(app, path+"/all", func(ctx context.Context, q data.AllQuery) ([]data.Ref, error) {
		a, err := Need(ctx, db, "viewer", perm("read"))
		if err != nil {
			return []data.Ref{}, err
		}
		return all(ctx, db, t, a.Workspace, q.Q)
	}, read, warp.Name("all"))

	warp.Get(app, path+"/{id}", func(ctx context.Context, in data.ID) (T, error) {
		a, err := Need(ctx, db, "viewer", perm("read"))
		if err != nil {
			var zero T
			return zero, err
		}
		return mine(ctx, a.Workspace, in.ID, false)
	}, read, warp.Name("show"))

	warp.Post(app, path, func(ctx context.Context, v T) (T, error) {
		a, err := Need(ctx, db, "member", perm("create"))
		if err != nil {
			return v, err
		}
		*P(&v).workspace() = a.Workspace
		err = db.Tx(ctx, func(ctx context.Context) error {
			if err := sameWorkspace(ctx, db, a.Workspace, &v, nil); err != nil {
				return err
			}
			if err := store.Create(ctx, &v); err != nil {
				return err
			}
			return queue(ctx, db, a.Workspace, t.Name, t.Singular, "created", recordID(&v))
		})
		if err != nil {
			return v, err
		}
		emit(ctx, a.Workspace, "created", recordID(&v))
		return v, nil
	}, read, warp.Name("create"))

	warp.Patch(app, path+"/{id}", func(ctx context.Context, in patchInput[T]) (T, error) {
		var out T
		a, err := Need(ctx, db, "member", perm("update"))
		if err != nil {
			return out, err
		}
		sent := warp.SentKeys(ctx)
		err = db.Tx(ctx, func(ctx context.Context) error {
			if out, err = mine(ctx, a.Workspace, in.ID, true); err != nil {
				return err
			}
			if len(sent) == 0 {
				return nil
			}
			if err := sameWorkspace(ctx, db, a.Workspace, &in.Body, sent); err != nil {
				return err
			}
			if out, err = store.Update(ctx, in.ID, &in.Body, sent); err != nil {
				return err
			}
			if err := queue(ctx, db, a.Workspace, t.Name, t.Singular, "updated", in.ID); err != nil {
				return err
			}
			emit(ctx, a.Workspace, "updated", in.ID)
			return nil
		})
		return out, err
	}, read, warp.Name("update"))

	warp.Delete(app, path+"/{id}", func(ctx context.Context, in data.ID) (warp.None, error) {
		a, err := Need(ctx, db, "administrator", perm("delete"))
		if err != nil {
			return warp.None{}, err
		}
		err = db.Tx(ctx, func(ctx context.Context) error {
			if _, err := mine(ctx, a.Workspace, in.ID, true); err != nil {
				return err
			}
			if err := store.Delete(ctx, in.ID); err != nil {
				return err
			}
			if err := queue(ctx, db, a.Workspace, t.Name, t.Singular, "deleted", in.ID); err != nil {
				return err
			}
			emit(ctx, a.Workspace, "deleted", in.ID)
			return nil
		})
		return warp.None{}, err
	}, read, warp.Name("remove"))
}

// recordID is the id data.Record holds.
func recordID(v any) int64 {
	return reflect.Indirect(reflect.ValueOf(v)).FieldByName("ID").Int()
}

// sameWorkspace checks each relation of v, of those sent (all when sent is
// nil), names a record of workspace ws, in the words data gives one that does
// not exist.
func sameWorkspace(ctx context.Context, db *data.DB, ws int64, v any, sent []string) error {
	l, ok := v.(Linked)
	if !ok {
		return nil
	}
	for _, link := range l.Links() {
		if link.ID == nil || sent != nil && !slices.Contains(sent, link.Field) {
			continue
		}
		var one int
		err := db.QueryRow(ctx, `SELECT 1 FROM `+link.Table+` WHERE id = ? AND workspace_id = ?`, *link.ID, ws).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return warp.Invalid(map[string]string{link.Field: fmt.Sprintf("No %s has id %d.", link.Singular, *link.ID)})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// maxAll is the most records all answers, as data's own.
const maxAll = 500

// all is the picker's list of workspace ws: each record's id and title,
// sorted by title, those whose title holds q when q is given.
func all(ctx context.Context, db *data.DB, t Table, ws int64, q string) ([]data.Ref, error) {
	out := []data.Ref{}
	if utf8.RuneCountInString(q) > 200 || strings.ContainsRune(q, 0) {
		return out, warp.Invalid(map[string]string{"q": "The search text cannot be searched for."})
	}
	query := `SELECT id, COALESCE(` + t.Title + `, '') FROM ` + t.Name + ` WHERE workspace_id = ?`
	args := []any{ws}
	if q != "" {
		query += ` AND LOWER(` + t.Title + `) LIKE ? ESCAPE '\'`
		r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
		args = append(args, "%"+strings.ToLower(r.Replace(q))+"%")
	}
	query += ` ORDER BY 2, id LIMIT ` + strconv.Itoa(maxAll+1)
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r data.Ref
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return out, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if len(out) > maxAll {
		return nil, &warp.Error{Status: 422, Code: "invalid", Message: fmt.Sprintf("This list has more than %d records; search it with ?q= instead.", maxAll)}
	}
	return out, nil
}
