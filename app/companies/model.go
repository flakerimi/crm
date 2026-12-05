// Package companies keeps the companies: the model, kept in the companies
// table, and its six routes under /api/companies. weft scaffold wrote it; it
// is yours to change.
package companies

import (
	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

// Company is one company of a workspace. Its id and two times come from
// data.Record and its workspace from workspaces.In, set by the store.
type Company struct {
	data.Record
	workspaces.In
	Name     string `json:"name" warp:"required,max=120" data:"sort,search"`
	Domain   string `json:"domain" warp:"url" data:"sort,search"`
	Industry string `json:"industry" data:"sort,search"`
	Phone    string `json:"phone" data:"sort,search"`
	Address  string `json:"address" data:"search"`
}
