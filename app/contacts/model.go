// Package contacts keeps the contacts: the model, kept in the contacts table,
// and its six routes under /api/contacts. weft scaffold wrote it; it is yours
// to change.
package contacts

import (
	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

// Contact is one contact. Its id and two times come from data.Record and are
// set by the store.
type Contact struct {
	data.Record
	workspaces.In
	FirstName string    `json:"first_name" warp:"required,max=80" data:"sort,search"`
	LastName  string    `json:"last_name" warp:"max=80" data:"sort,search"`
	Email     string    `json:"email" warp:"email" data:"sort,search"`
	Phone     string    `json:"phone" data:"sort,search"`
	Title     string    `json:"title" data:"sort,search"`
	CompanyID *int64    `json:"company_id" data:"sort,filter,belongs_to=companies"`
	Company   *data.Ref `json:"company,omitempty" warp:"readonly"`
	Notes     string    `json:"notes" data:"search"`
}

// Links is the contact's relation, which names a company of its workspace.
func (c *Contact) Links() []workspaces.Link {
	return []workspaces.Link{{Field: "company_id", Table: "companies", Singular: "company", ID: c.CompanyID}}
}
