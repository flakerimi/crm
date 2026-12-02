package activities

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

type module struct{}

func (module) Name() string { return "activities" }

// Register adds the six routes of the activities, each behind its permission:
// activities:read to list, all and show, activities:create, activities:edit
// and activities:delete.
func (module) Register(app *warp.App) error {
	store := data.NewStore[Activity](data.For(app), "activities")
	data.Resource(app, "/activities", store, data.PerAction(auth.Per("activities")))
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
