package sftptab

// EditCopy is what a copy of an edit is called, or why there is none.
type EditCopy struct {
	Name    string  `json:"name"` // as shown
	Problem Problem `json:"problem"`
}

func (t *Tabs) UploadEdit(id string) (conn string)  { return "" }
func (t *Tabs) SaveEditCopy(id, to string) EditCopy { return EditCopy{} }
func (t *Tabs) DiscardEdit(id string) Problem       { return Problem{} }
func (t *Tabs) GiveUp(conn string)                  {}
