// Package workspaces keeps the workspaces, their members and their roles,
// says which workspace a request is for, and gives the four resources their
// six routes inside it. docs/workspaces.md is its contract.
package workspaces

import "github.com/flakerimi/weft/warp/data"

// Workspace is one customer company's space: its people and its records.
type Workspace struct {
	data.Record
	Name string `json:"name" warp:"required,max=120" data:"sort,search"`
}

// Membership gives one account one role in one workspace.
type Membership struct {
	data.Record
	WorkspaceID int64  `json:"workspace_id" data:"filter"`
	UserID      int64  `json:"user_id" data:"filter"`
	Role        string `json:"role" warp:"enum=owner|administrator|member|viewer"`
}

// Choice is the workspace an account last selected: the one a new tab
// opens on.
type Choice struct {
	data.Record
	UserID      int64 `json:"user_id" warp:"unique"`
	WorkspaceID int64 `json:"workspace_id"`
}

// View is a workspace as one account sees it: with its role there, and
// whether a new tab opens on it.
type View struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Current bool   `json:"current"`
}

// Member is one member of a workspace.
type Member struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

// In puts a record in a workspace. A model of the four resources embeds it;
// the store sets it from the request and no body changes it.
type In struct {
	WorkspaceID int64 `json:"workspace_id" warp:"readonly" data:"filter"`
}

func (i *In) workspace() *int64 { return &i.WorkspaceID }

// Link is one relation of a record to a record of another resource, which
// must be in the same workspace.
type Link struct {
	Field    string // the json name, such as company_id
	Table    string // the table it names, such as companies
	Singular string // its record, such as company
	ID       *int64 // the id, or nil for none
}

// Linked is a record with relations.
type Linked interface {
	Links() []Link
}

// rank orders the roles: owner above administrator above member above
// viewer; anything else is none.
func rank(role string) int {
	switch role {
	case "owner":
		return 4
	case "administrator":
		return 3
	case "member":
		return 2
	case "viewer":
		return 1
	}
	return 0
}
