package daemon

// The switches of the saved sign-ins (SYNC-03). A secret is moved between this Mac's Keychain and iCloud
// Keychain here, in the background service, and the page gets a code. For a handoff it is a write like
// others (freezeGate), but a slow Keychain can take longer than the handoff waits for it. The handoff then
// rolls back and this service goes on. Outside the gate the service could end in the middle of a change.

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"

	"github.com/scottkw/portty/internal/sshconn"
)

func (a *API) handleSyncSignIn(w http.ResponseWriter, r *http.Request) {
	var req SyncSignInRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSSHQuestion)).Decode(&req); err != nil ||
		!sshconn.ValidID(req.ConnectionID) ||
		!slices.Contains([]string{sshconn.SecretPassword, sshconn.SecretPassphrase, sshconn.SecretKey}, req.Kind) ||
		!slices.Contains([]string{sshconn.SyncOn, sshconn.SyncOnThisMac, sshconn.SyncOnICloud, sshconn.SyncOffHere, sshconn.SyncOffForAll}, req.Action) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	var outcome, write string
	var err error
	if req.Action == sshconn.SyncOffHere || req.Action == sshconn.SyncOffForAll {
		outcome, err = sshconn.TurnSyncOff(req.ConnectionID, req.Kind, req.Action, req.Write)
	} else if entries, _ := sshconn.OpenCatalog(daemonConfigDir()).List(); !slices.ContainsFunc(entries, func(e sshconn.Entry) bool {
		return e.ID == req.ConnectionID && e.State == ""
	}) {
		// Deleted, here or on another Mac: that Mac goes on taking its items away (cloudsync's Later).
		outcome = sshconn.SyncChanged
	} else {
		outcome, write, err = sshconn.TurnSyncOn(req.ConnectionID, req.Kind, req.Action, req.Write)
	}
	// err has macOS's status number, and no name.
	log.Printf("ssh-signins: %s %s: %s, %v", req.Kind, req.Action, outcome, err)
	writeJSON(w, http.StatusOK, SyncSignInResponse{Status: outcome, Write: write})
}
