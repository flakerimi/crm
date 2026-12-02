package contacts

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
)

type module struct{}

func (module) Name() string { return "contacts" }

// Register adds the six routes of the contacts, each behind its permission:
// contacts:read to list, all and show, contacts:create, contacts:edit and
// contacts:delete.
func (module) Register(app *warp.App) error {
	store := data.NewStore[Contact](data.For(app), "contacts")
	data.Resource(app, "/contacts", store, data.PerAction(auth.Per("contacts")))
	return nil
}

// Module returns the module, for app/modules.go to list.
func Module() warp.Module { return module{} }
