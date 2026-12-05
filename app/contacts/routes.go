package contacts

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

type module struct{}

func (module) Name() string { return "contacts" }

// Register adds the six routes of the contacts, each acting in the workspace
// the request names, by the role the account has there (docs/workspaces.md).
func (module) Register(app *warp.App) error {
	store := data.NewStore[Contact](data.For(app), "contacts")
	workspaces.Resource(app, "/contacts", store, workspaces.Table{Name: "contacts", Singular: "contact", Title: "first_name"})
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
