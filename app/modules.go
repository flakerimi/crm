// Package app lists the modules of the app.
package app

import (
	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/auth"
	"github.com/flakerimi/weft/warp/data"
	"github.com/flakerimi/weft/warp/events"
	"github.com/flakerimi/weft/warp/live"
	"github.com/flakerimi/weft/warp/mail"
	"github.com/flakerimi/weft/warp/middleware"
	"github.com/flakerimi/weft/warp/storage"

	"crm/app/activities"
	"crm/app/companies"
	"crm/app/contacts"
	"crm/app/deals"
	"crm/app/workspaces"
)

// Modules is the one list of the app's modules, in the order they start:
// middleware first, so every line the others log is in its format; then the
// database, since the login keeps its users in it, mail, which sends the
// login's links, events and storage, the login, live, and the workspaces,
// which the four resources act in. weft scaffold adds each resource it makes
// at the end.
func Modules() []warp.Module {
	return []warp.Module{
		middleware.Module(),
		data.Module(),
		mail.Module(),
		events.Module(),
		storage.Module(),
		auth.Module(),
		live.Module(),
		workspaces.Module(),
		companies.Module(),
		contacts.Module(),
		deals.Module(),
		activities.Module(),
	}
}
