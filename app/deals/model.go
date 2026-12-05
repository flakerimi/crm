// Package deals keeps the deals: the model, kept in the deals table, and its
// six routes under /api/deals. weft scaffold wrote it; it is yours to change.
package deals

import (
	"time"

	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

// Deal is one deal. Its id and two times come from data.Record and are set by
// the store.
type Deal struct {
	data.Record
	workspaces.In
	Title     string     `json:"title" warp:"required,max=160" data:"sort,search"`
	Amount    float64    `json:"amount" warp:"min=0" data:"sort"`
	Stage     string     `json:"stage" warp:"required,enum=lead|qualified|proposal|won|lost" data:"sort,filter"`
	CloseDate *time.Time `json:"close_date" warp:"date" data:"sort"`
	CompanyID *int64     `json:"company_id" data:"sort,filter,belongs_to=companies"`
	Company   *data.Ref  `json:"company,omitempty" warp:"readonly"`
	ContactID *int64     `json:"contact_id" data:"sort,filter,belongs_to=contacts"`
	Contact   *data.Ref  `json:"contact,omitempty" warp:"readonly"`
	Notes     string     `json:"notes" data:"search"`
	// WonAt is when the deal's stage last became won, set by the server
	// (wonAt in routes.go) and cleared when it leaves won. A deal won before
	// the app kept it has none: when it was won is not known.
	WonAt *time.Time `json:"won_at" warp:"readonly" data:"sort"`
	// SeenStage is the stage wonAt last saw, so that it can tell a move into
	// won from an edit of a deal that was won already. Empty on a deal from
	// before the app kept it.
	SeenStage string `json:"seen_stage" warp:"readonly"`
}

// Links is the deal's relations, which name records of its workspace.
func (d *Deal) Links() []workspaces.Link {
	return []workspaces.Link{
		{Field: "company_id", Table: "companies", Singular: "company", ID: d.CompanyID},
		{Field: "contact_id", Table: "contacts", Singular: "contact", ID: d.ContactID},
	}
}
