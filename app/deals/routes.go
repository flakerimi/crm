package deals

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

type module struct {
	store *data.Store[Deal]
}

func (*module) Name() string { return "deals" }

// Register adds the six routes of the deals, each behind its permission:
// deals:read to list, all and show, deals:create, deals:edit and
// deals:delete; and GET /api/deals/stats, the pipeline the dashboard draws,
// behind deals:read.
func (m *module) Register(app *warp.App) error {
	m.store = data.NewStore[Deal](data.For(app), "deals")
	data.Resource(app, "/deals", m.store, data.PerAction(auth.Per("deals")))
	warp.Get(app, "/deals/stats", m.stats, warp.Name("stats"), auth.Can("deals:read"))
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return &module{} }
