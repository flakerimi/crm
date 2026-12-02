package companies

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

type module struct{}

func (module) Name() string { return "companies" }

// Register adds the six routes of the companies, each behind its permission:
// companies:read to list, all and show, companies:create, companies:edit and
// companies:delete.
func (module) Register(app *warp.App) error {
	store := data.NewStore[Company](data.For(app), "companies")
	data.Resource(app, "/companies", store, data.PerAction(auth.Per("companies")))
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
