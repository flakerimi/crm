package companies

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

type module struct{}

func (module) Name() string { return "companies" }

// Register adds the six routes of the companies, each acting in the workspace
// the request names, by the role the account has there (docs/workspaces.md).
func (module) Register(app *warp.App) error {
	store := data.NewStore[Company](data.For(app), "companies")
	workspaces.Resource(app, "/companies", store, workspaces.Table{Name: "companies", Singular: "company", Title: "name"})
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
