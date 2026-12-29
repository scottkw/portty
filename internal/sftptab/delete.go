package sftptab

import "errors"

// ErrNoTrash is what the function given to Trash returns for a disk without one.
var ErrNoTrash = errors.New("this disk has no Trash")

// Count is the open question of a delete on the server: what it is about, and what was
// found inside so far.
type Count struct {
	ID     int    `json:"id"`
	Items  int    `json:"items"` // everything inside, the selected items not included
	Links  bool   `json:"links"` // some are links, selected or inside
	Done   bool   `json:"done"`
	Reason string `json:"reason"` // set: some folder couldn't be read, there may be more

	Of      int      `json:"of"`      // how many items are selected
	Kind    string   `json:"kind"`    // of the one item, as in Item; "" for several
	Folders bool     `json:"folders"` // some of them are folders
	Path    string   `json:"path"`    // of the one item, or of the folder that several are in
	Names   []string `json:"names"`   // the first five
}

// Trash moves items of a folder on show on the Mac to the Trash.
func (t *Tab) Trash(in int, items []int, trash func(path string) error) Changed { return Changed{} }

// CountDelete opens the question whether to delete items.
func (t *Tab) CountDelete(in int, items []int) (Count, Problem) { return Count{}, Problem{} }

// CountDeleteAgain opens it for what a row didn't delete.
func (t *Tab) CountDeleteAgain(row int) (Count, Problem) { return Count{}, Problem{} }

// StopDelete closes the question id.
func (t *Tab) StopDelete(id int) {}

// DeleteItems deletes what the question id is about.
func (t *Tab) DeleteItems(id int) Problem { return Problem{} }
