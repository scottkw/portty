package sftptab

import "errors"

var errNoMode = errors.New("the server doesn't say which permissions it has")

// SetPermissions changes permission bits of items of a folder on the server.
func (t *Tab) SetPermissions(in int, items []int, set, clear uint32) Changed {
	return Changed{}
}
