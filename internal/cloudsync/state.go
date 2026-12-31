package cloudsync

import (
	"encoding/json"
	"os"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

const (
	stateFile   = "icloud-sync.json"
	stateSchema = 1
)

// Why sync is off, when it wasn't the user's switch.
const (
	OffAccount = "account" // this Mac has another Apple Account now
)

// state is icloud-sync.json: what this Mac remembers about its sync.
type state struct {
	SchemaVersion int  `json:"schemaVersion"`
	On            bool `json:"on"`
	Ever          bool `json:"ever"` // it was on at some time
	// Account is the Apple Account that sync is for, as Store.Account gave it. None means that none has
	// been seen since the user turned it on. It stays after turning off.
	Account []byte `json:"account,omitempty"`
	Off     string `json:"off,omitempty"`    // why it is off: "" is the user's switch
	Banner  bool   `json:"banner,omitempty"` // the user hasn't seen yet that it turned itself off
	// Arrived is when a record of another Mac last replaced or joined one here.
	Arrived time.Time `json:"arrived,omitzero"`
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
	s.Ever = s.Ever || s.On
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return sshconn.ReplaceFile(path, append(b, '\n'))
}
