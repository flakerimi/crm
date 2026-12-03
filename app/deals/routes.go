package deals

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/events"
)

type module struct {
	db    *data.DB
	store *data.Store[Deal]
}

func (*module) Name() string { return "deals" }

// Register adds the six routes of the deals, each behind its permission:
// deals:read to list, all and show, deals:create, deals:edit and
// deals:delete; and GET /api/deals/stats, the pipeline the dashboard draws,
// behind deals:read. It keeps won_at in step with the stage after every
// change of a deal.
func (m *module) Register(app *warp.App) error {
	m.db = data.For(app)
	m.store = data.NewStore[Deal](m.db, "deals")
	data.Resource(app, "/deals", m.store, data.PerAction(auth.Per("deals")))
	warp.Get(app, "/deals/stats", m.stats, warp.Name("stats"), auth.Can("deals:read"))
	bus := events.For(app)
	bus.On("deals.created", m.wonAt)
	bus.On("deals.updated", m.wonAt)
	return nil
}

// wonAt runs after a deal is made or changed: a won deal with no won_at gets
// the store's time, and a deal that is no longer won loses it. An edit that
// leaves a won deal won keeps the time it was won; the write it makes emits
// deals.updated again, which then changes nothing.
func (m *module) wonAt(ctx context.Context, e events.Event) {
	id, ok := eventID(e)
	if !ok {
		return
	}
	d, err := m.store.Get(ctx, id)
	if err != nil {
		return // deleted since, or the database is gone: nothing to keep
	}
	switch won := d.Stage == "won"; {
	case won && d.WonAt == nil:
		now := m.db.Now()
		d.WonAt = &now
	case !won && d.WonAt != nil:
		d.WonAt = nil
	default:
		return
	}
	if _, err := m.store.Update(ctx, id, &d, []string{"won_at"}); err != nil {
		slog.Error("deals: could not keep won_at", "id", id, "err", err)
	}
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
