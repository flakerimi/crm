// Package deals keeps the deals: the model, kept in the deals table, and its
// six routes under /api/deals. weft scaffold wrote it; it is yours to change.
package deals

import (
	"time"

	"github.com/flakerimi/weft/warp/data"
)

// Deal is one deal. Its id and two times come from data.Record and are set by
// the store.
type Deal struct {
	data.Record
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
	// (wonAt in routes.go) and cleared when it leaves won.
	WonAt *time.Time `json:"won_at" warp:"readonly" data:"sort"`
}
