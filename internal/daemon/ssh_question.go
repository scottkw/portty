package daemon

// The question to save a sign-in (CRED-02). A session's supervisor posts it and
// the request stays open until someone answers, so the question lives exactly as
// long as the supervisor waits and is gone with its request. The secret stays in
// the supervisor. The answer's outcome comes back as the supervisor's next
// post. Socket only.

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

const (
	// saveAnswerTimeout bounds how long PUT waits for the supervisor's outcome.
	saveAnswerTimeout = 15 * time.Second
	maxSSHQuestion    = 4096
)

// saveAsk is one session's question, guarded by askMu.
type saveAsk struct {
	q       sshconn.SaveQuestion
	action  chan string // PUT to the waiting POST
	outcome chan string // to the waiting PUT; nil until one answered
}

func (a *API) handleAskSSHQuestion(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	if _, ok := a.engine.Manager().Get(sid); !ok {
		http.NotFound(w, r)
		return
	}
	var q sshconn.SaveQuestion
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSSHQuestion)).Decode(&q); err != nil || q.ID == "" {
		http.Error(w, "invalid question", http.StatusBadRequest)
		return
	}
	outcome := q.Outcome
	q.Outcome = ""
	ask := &saveAsk{q: q, action: make(chan string, 1)}
	over := outcome == sshconn.OutcomeSaved || outcome == sshconn.OutcomeDone

	a.askMu.Lock()
	if prev := a.asks[sid]; prev != nil && prev.outcome != nil {
		// The PUT on the question before gets what its supervisor reports.
		if prev.q.ID == q.ID && slices.Contains([]string{sshconn.OutcomeSaved, sshconn.OutcomeDone, sshconn.OutcomeLocked, sshconn.OutcomeFailed}, outcome) {
			prev.outcome <- outcome
		} else {
			prev.outcome <- sshconn.OutcomeFailed
		}
	}
	if over {
		delete(a.asks, sid)
	} else {
		a.asks[sid] = ask
	}
	a.askMu.Unlock()
	if over {
		writeJSON(w, http.StatusOK, SSHQuestionAction{})
		return
	}
	a.askChanged(sid)

	select {
	case action := <-ask.action:
		writeJSON(w, http.StatusOK, SSHQuestionAction{Action: action})
	case <-r.Context().Done(): // the supervisor stopped waiting
		a.dropAsk(sid, ask, sshconn.OutcomeExpired)
	}
}

// dropAsk removes ask if it is still the session's; outcome goes to whoever
// answered it.
func (a *API) dropAsk(sid string, ask *saveAsk, outcome string) {
	a.askMu.Lock()
	current := a.asks[sid] == ask
	if current {
		delete(a.asks, sid)
		if ask.outcome != nil {
			ask.outcome <- outcome
		}
	}
	a.askMu.Unlock()
	if current {
		a.askChanged(sid)
	}
}

// askChanged tells the session's viewers to ask about its question again.
func (a *API) askChanged(sid string) {
	if hub, ok := a.engine.Manager().Get(sid); ok {
		hub.RepeatLink()
	}
}

func (a *API) handleGetSSHQuestion(w http.ResponseWriter, r *http.Request) {
	a.askMu.Lock()
	ask := a.asks[r.PathValue("id")]
	open := ask != nil && ask.outcome == nil
	var q sshconn.SaveQuestion
	if open {
		q = ask.q
	}
	a.askMu.Unlock()
	if !open {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

// handleAnswerSSHQuestion hands the action to the waiting supervisor and returns
// what became of it. The first answer wins.
func (a *API) handleAnswerSSHQuestion(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	var answer SSHQuestionAnswer
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSSHQuestion)).Decode(&answer); err != nil ||
		!slices.Contains([]string{sshconn.ActionSave, sshconn.ActionNever, sshconn.ActionNotNow}, answer.Action) {
		http.Error(w, "invalid answer", http.StatusBadRequest)
		return
	}
	reply := func(outcome string) {
		log.Printf("ssh-question: session %.8q action %s outcome %s", sid, answer.Action, outcome)
		writeJSON(w, http.StatusOK, SSHQuestionOutcome{Outcome: outcome})
	}

	a.askMu.Lock()
	ask := a.asks[sid]
	if ask == nil || ask.q.ID != answer.ID || ask.outcome != nil {
		a.askMu.Unlock()
		reply(sshconn.OutcomeExpired)
		return
	}
	// Written here and not by the supervisor: a file that can't be written leaves
	// the question as it was.
	if answer.Action == sshconn.ActionNever {
		info := a.engine.sshInfo(sid)
		if info == nil || sshconn.OpenCatalog(daemonConfigDir()).SetOffer(info.ConnectionID, sshconn.OfferNever) != nil {
			a.askMu.Unlock()
			reply(sshconn.OutcomeFailed)
			return
		}
	}
	outcome := make(chan string, 1)
	ask.outcome = outcome
	ask.action <- answer.Action
	a.askMu.Unlock()
	a.askChanged(sid) // the first answer wins: it leaves every other app

	select {
	case o := <-outcome:
		reply(o)
	case <-time.After(saveAnswerTimeout):
		a.dropAsk(sid, ask, sshconn.OutcomeFailed)
		reply(sshconn.OutcomeFailed)
	case <-r.Context().Done():
	}
}

// sshInfo is what an SSH session connected to, nil for any other.
func (e *SessionEngine) sshInfo(id string) *SSHInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sshInfos[id]
}
