package deals

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/events"

	"crm/app/workspaces"
)

type module struct {
	db    *data.DB
	store *data.Store[Deal]
}

func (*module) Name() string { return "deals" }

// Register adds the six routes of the deals, each acting in the workspace
// the request names (docs/workspaces.md), and GET /api/deals/stats, the
// pipeline of that workspace the dashboard draws, for any member of it. It keeps won_at in step with the stage after every
// change of a deal.
func (m *module) Register(app *warp.App) error {
	m.db = data.For(app)
	m.store = data.NewStore[Deal](m.db, "deals")
	workspaces.Resource(app, "/deals", m.store, workspaces.Table{Name: "deals", Singular: "deal", Title: "title"})
	warp.Get(app, "/deals/stats", m.stats, warp.Name("stats"), auth.Can("deals:read"))
	bus := events.For(app)
	bus.On("deals.created", m.wonAt)
	bus.On("deals.updated", m.wonAt)
	return nil
}

// wonAt runs after a deal is made or changed, and stamps won_at with the
// store's time only when the deal is won now and was not before: made won,
// or moved into won from a stage it has been seen in. A deal that leaves won
// loses its won_at. Any other change keeps won_at as it is, unknown on a
// deal won before the app kept it. seen_stage then records the stage, and
// the write emits deals.updated again, which changes nothing.
func (m *module) wonAt(ctx context.Context, e events.Event) {
	id, ok := eventID(e)
	if !ok {
		return
	}
	d, err := m.store.Get(ctx, id)
	if err != nil {
		return // deleted since, or the database is gone: nothing to keep
	}
	fields := []string{}
	won, wasWon := d.Stage == "won", d.SeenStage == "won"
	seen := d.SeenStage != "" || e.Name == "deals.created"
	switch {
	case won && !wasWon && seen:
		now := m.db.Now()
		d.WonAt = &now
		fields = append(fields, "won_at")
	case !won && d.WonAt != nil:
		d.WonAt = nil
		fields = append(fields, "won_at")
	}
	if d.SeenStage != d.Stage {
		d.SeenStage = d.Stage
		fields = append(fields, "seen_stage")
	}
	if len(fields) == 0 {
		return
	}
	if _, err := m.store.Update(ctx, id, &d, fields); err != nil {
		slog.Error("deals: could not keep won_at", "id", id, "err", err)
	}
}

// Start runs before the app serves: a deal from before seen_stage was kept
// is given its stage as seen, so that its first edit after the upgrade is
// judged against the stage it had. A won one keeps no won_at, since when it
// was won is not known; one moved into won by that edit is stamped.
func (m *module) Start(ctx context.Context) error {
	_, err := m.db.Exec(ctx, `UPDATE deals SET seen_stage = stage WHERE seen_stage IS NULL OR seen_stage = ''`)
	return err
}

// eventID is the deal's id in a store event, whose data is {"id": n}.
func eventID(e events.Event) (int64, bool) {
	var p struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal(e.Data, &p) != nil || p.ID == 0 {
		return 0, false
	}
	return p.ID, true
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return &module{} }
