package sftptab

// MacApp is an app of this Mac that texts of servers are opened in. It never comes from the page.
type MacApp struct {
	Path   string // of its bundle
	Bundle string // its bundle ID
	Name   string // as Finder shows it, and fit for the page
}

// StopEdit ends the wait for an app that is opening the file of an edit.
func (t *Tabs) StopEdit(id string) {}
