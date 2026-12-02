// Package companies keeps the companies: the model, kept in the companies
// table, and its six routes under /api/companies. weft scaffold wrote it; it
// is yours to change.
package companies

import "github.com/flakerimi/weft/warp/data"

// Company is one company. Its id and two times come from data.Record and are
// set by the store.
type Company struct {
	data.Record
	Name     string `json:"name" warp:"required,max=120" data:"sort,search"`
	Domain   string `json:"domain" warp:"url" data:"sort,search"`
	Industry string `json:"industry" data:"sort,search"`
	Phone    string `json:"phone" data:"sort,search"`
	Address  string `json:"address" data:"search"`
}
