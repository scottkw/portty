package sftptab

// EditQuestion is what an upload can't decide by itself. It never changes: another problem or other
// facts make a new one.
type EditQuestion struct {
	ID     int    `json:"id"`     // an answer to another one does nothing
	Kind   string `json:"kind"`   // changed: the server has something else than the edit began with
	Why    string `json:"why"`    // the code, as of Opened, that keeps the server's version from opening here; "" when it can
	Server Stamp  `json:"server"` // what is there
	Mine   Stamp  `json:"mine"`
	// Problem is why the last try to get the server's version changed nothing. Its code is server, or
	// downloads when it was the user's own version that couldn't be put there.
	Problem Problem `json:"problem"`
}

// EditAnswer is what the page has to show after an answer: the edit that took the place of the
// asked one, with its text, and what the user's version is called in Downloads. Edit is nil when
// there is nothing.
type EditAnswer struct {
	Edit *Edit  `json:"edit"`
	Text string `json:"text"`
	Copy string `json:"copy"`
}

// AnswerEdit answers the question of an edit, once: cancel, overwrite, or server for the server's version.
func (t *Tabs) AnswerEdit(id string, question int, action string) EditAnswer { return EditAnswer{} }
