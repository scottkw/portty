package cloudsync

import (
	"encoding/json"
	"os"

	"github.com/scottkw/portty/internal/sshconn"
)

const (
	stateFile   = "icloud-sync.json"
	stateSchema = 1
)

// state is icloud-sync.json: what this Mac remembers about its sync.
type state struct {
	SchemaVersion int  `json:"schemaVersion"`
	On            bool `json:"on"`
	// Account is the Apple Account that sync was turned on for, as Store.Account gave it; none when
	// this Mac had no iCloud identity then. It stays after turning off.
	Account []byte `json:"account,omitempty"`
}

// loadState reads the file. One that is missing, can't be read or comes from a newer Portty means
// off, and only the user's switch replaces it.
func loadState(path string) state {
	var s state
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &s) != nil || s.SchemaVersion != stateSchema {
		return state{}
	}
	return s
}

func (s state) save(path string) error {
	s.SchemaVersion = stateSchema
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return sshconn.ReplaceFile(path, append(b, '\n'))
}
