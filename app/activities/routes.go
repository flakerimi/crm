package activities

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

type module struct{}

func (module) Name() string { return "activities" }

// Register adds the six routes of the activities, each acting in the workspace
// the request names, by the role the account has there (docs/workspaces.md).
func (module) Register(app *warp.App) error {
	store := data.NewStore[Activity](data.For(app), "activities")
	workspaces.Resource(app, "/activities", store, workspaces.Table{Name: "activities", Singular: "activity", Title: "subject"})
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
