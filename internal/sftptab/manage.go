package sftptab

import "errors"

// Changed is what became of a change that the user made to the items of a folder.
type Changed struct {
	Problem Problem `json:"problem"`
	Select  int     `json:"select"` // the new or renamed item: it has this ID when the folder is read again
	Failed  int     `json:"failed"` // how many items weren't moved
}

var errStub = errors.New("not written yet")

// NewFolder makes a folder in a folder on show.
func (t *Tab) NewFolder(side string, folder int, name string) Changed {
	return Changed{Problem: failed(errStub, "")}
}

// Rename gives an item of a folder on show another name.
func (t *Tab) Rename(side string, folder, item int, name string) Changed {
	return Changed{Problem: failed(errStub, "")}
}

// Move moves items of a folder on show into another folder of the same side.
func (t *Tab) Move(side string, folder int, items []int, to Target) Changed {
	return Changed{Problem: failed(errStub, "")}
}
