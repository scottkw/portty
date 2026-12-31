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
	OffRemoved = "removed" // the copy in iCloud was removed, here or on another Mac
)

// state is icloud-sync.json: what this Mac remembers about its sync.
type state struct {
	SchemaVersion int  `json:"schemaVersion"`
	On            bool `json:"on"`
	Ever          bool `json:"ever"` // it was on at some time
	// Account is the Apple Account that sync is for, as Store.Account gave it. None means that none has
	// been seen since the user turned it on. It stays after turning off.
	Account []byte    `json:"account,omitempty"`
	TurnOn  string    `json:"turnOn,omitempty"` // the turn-on ID while it is on (remove.go)
	Off     string    `json:"off,omitempty"`    // why it is off: "" is the user's switch
	OffAt   time.Time `json:"offAt,omitzero"`   // when the removal was asked for
	Banner  bool      `json:"banner,omitempty"` // the user hasn't seen yet that it turned itself off
	// Arrived is when a record of another Mac last replaced or joined one here.
	Arrived time.Time `json:"arrived,omitzero"`
	// Forget are the connections that other Macs deleted and whose sign-ins here still have to go.
	Forget []string `json:"forget,omitempty"`
	// Later are the connections deleted here that other Macs may have. Their sign-ins in iCloud Keychain go
	// once iCloud has the deletion, also those that come only then.
	Later map[string]deletedHere `json:"later,omitempty"`
	// Markers are those of the removals asked for here, by key, until sync is turned on again.
	Markers map[string]string `json:"markers,omitempty"`
}

type deletedHere struct {
	Account []byte    `json:"account,omitempty"` // the Apple Account of then
	Sent    time.Time `json:"sent,omitzero"`     // since when iCloud has the deletion: the note stays for keepLater
}

// loadState reads the file. One that is missing, can't be read or comes from a newer Portty means
// off, and only the user's switch replaces it.
func loadState(path string) state {
	var s state
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &s) != nil || s.SchemaVersion != stateSchema || s.On && !sshconn.ValidID(s.TurnOn) {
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
