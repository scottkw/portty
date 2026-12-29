package daemon

// Phase 29 (CRED-02, contract 8): the viewing Mac's half of the question to
// save. It asks the host's share server (webserver/ssh_question.go) with the
// capability held for the session, as a port grant does. No secret is ever on
// this Mac: a question and an outcome are all that cross.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

// The host waits saveAnswerTimeout for its supervisor; this waits a little more.
const peerQuestionTimeout = saveAnswerTimeout + 5*time.Second

func (a *API) handlePeerSSHQuestion(w http.ResponseWriter, r *http.Request) {
	var req SSHPeerQuestion
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSSHQuestion)).Decode(&req); err != nil || req.SessionID == "" {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	reply := a.askHost(r.Context(), req)
	// Whatever isn't known: no question to a read, unreachable to an answer.
	if req.Action != "" && reply.Outcome == "" {
		reply.Outcome = "unreachable"
	}
	writeJSON(w, http.StatusOK, reply)
}

// askHost returns what the host said of it that this build understands.
func (a *API) askHost(ctx context.Context, req SSHPeerQuestion) (reply SSHPeerReply) {
	baseURL, ip, capToken, held := a.remoteCaps.Get(req.SessionID)
	base, err := url.Parse(baseURL)
	if !held || err != nil {
		return reply
	}
	ctx, cancel := context.WithTimeout(ctx, peerQuestionTimeout)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"id": req.ID, "action": req.Action})
	u := "https://" + base.Host + "/api/peer/sessions/" + url.PathEscape(req.SessionID) + "/ssh-question"
	post, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return reply
	}
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("X-Portty-Cap", capToken)
	client := *a.peerClient(base.Hostname(), ip)
	client.Timeout = peerQuestionTimeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer client.CloseIdleConnections()
	resp, err := client.Do(post)
	if err != nil {
		return reply
	}
	defer resp.Body.Close()
	var got SSHPeerReply
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&got) != nil {
		return reply
	}
	if req.Action == "" {
		if got.Question != nil && got.Question.ID != "" && len(got.Question.Kinds) > 0 { // the banner needs both
			reply.Question = got.Question
		}
		return reply
	}
	if slices.Contains([]string{sshconn.OutcomeSaved, sshconn.OutcomeDone, sshconn.OutcomeLocked, sshconn.OutcomeFailed, sshconn.OutcomeExpired, sshconn.OutcomeUnusable}, got.Outcome) {
		reply.Outcome = got.Outcome
	}
	return reply
}
