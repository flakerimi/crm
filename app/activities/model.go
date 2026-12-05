// Package activities keeps the activities: the model, kept in the activities
// table, and its six routes under /api/activities. weft scaffold wrote it; it
// is yours to change.
package activities

import (
	"time"

	"github.com/flakerimi/weft/warp/data"

	"crm/app/workspaces"
)

// Activity is one activity. Its id and two times come from data.Record and
// are set by the store.
type Activity struct {
	data.Record
	workspaces.In
	Kind      string     `json:"kind" warp:"required,enum=note|call|email|meeting" data:"sort,filter"`
	Subject   string     `json:"subject" warp:"required,max=200" data:"sort,search"`
	Body      string     `json:"body" data:"search"`
	DueAt     *time.Time `json:"due_at" data:"sort"`
	Done      bool       `json:"done" data:"sort,filter"`
	ContactID *int64     `json:"contact_id" data:"sort,filter,belongs_to=contacts"`
	Contact   *data.Ref  `json:"contact,omitempty" warp:"readonly"`
	DealID    *int64     `json:"deal_id" data:"sort,filter,belongs_to=deals"`
	Deal      *data.Ref  `json:"deal,omitempty" warp:"readonly"`
}

// Links is the activity's relations, which name records of its workspace.
func (a *Activity) Links() []workspaces.Link {
	return []workspaces.Link{
		{Field: "contact_id", Table: "contacts", Singular: "contact", ID: a.ContactID},
		{Field: "deal_id", Table: "deals", Singular: "deal", ID: a.DealID},
	}
}
