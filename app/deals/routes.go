package deals

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

type module struct{}

func (module) Name() string { return "deals" }

// Register adds the six routes of the deals, each behind its permission:
// deals:read to list, all and show, deals:create, deals:edit and
// deals:delete.
func (module) Register(app *warp.App) error {
	store := data.NewStore[Deal](data.For(app), "deals")
	data.Resource(app, "/deals", store, data.PerAction(auth.Per("deals")))
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
