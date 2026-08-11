package main

import (
	"net/http"
	"sync"
	"time"
)

// cliAuthSession bridges a locally-running MCP server/CLI (which has no
// session token yet) to an interactive browser login. It's deliberately
// in-memory only, short-lived, and single-use - unlike platform Sessions,
// there's no reason for these to survive a go-worker restart.
type cliAuthSession struct {
	ID        string
	Status    string // "pending" | "approved"
	Token     string
	CreatedAt time.Time
}

const cliAuthSessionTTL = 5 * time.Minute

type cliAuthManager struct {
	mu       sync.Mutex
	sessions map[string]*cliAuthSession
}

func newCliAuthManager() *cliAuthManager {
	return &cliAuthManager{sessions: map[string]*cliAuthSession{}}
}

func (m *cliAuthManager) create() *cliAuthSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	session := &cliAuthSession{ID: newID(), Status: "pending", CreatedAt: time.Now()}
	m.sessions[session.ID] = session
	return session
}

// approve marks a pending session approved with the given token. Returns
// false if the session doesn't exist, already expired, or was already used.
func (m *cliAuthManager) approve(id, token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[id]
	if !ok || time.Since(session.CreatedAt) > cliAuthSessionTTL || session.Status != "pending" {
		return false
	}
	session.Status = "approved"
	session.Token = token
	return true
}

// poll returns the session's status. An approved session is single-use - it's
// deleted once read here, so a captured browserUrl can't be replayed to steal
// the token after the legitimate poller has already picked it up.
func (m *cliAuthManager) poll(id string) (*cliAuthSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[id]
	if !ok || time.Since(session.CreatedAt) > cliAuthSessionTTL {
		return nil, false
	}
	if session.Status == "approved" {
		delete(m.sessions, id)
	}
	return session, true
}

func (s *server) handleCliAuthStart(w http.ResponseWriter, r *http.Request) {
	session := s.cliAuth.create()
	uiURL := getEnv("CONTROL_PLANE_UI_URL", "http://localhost:5173")
	writeJSON(w, http.StatusCreated, map[string]string{
		"sessionId":  session.ID,
		"browserUrl": uiURL + "/cli-login?session=" + session.ID,
	})
}

func (s *server) handleCliAuthPoll(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("sessionId")
	session, ok := s.cliAuth.poll(sessionID)
	if !ok {
		writeError(w, http.StatusNotFound, "cli auth session not found or expired")
		return
	}
	if session.Status == "approved" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "approved", "token": session.Token})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "pending"})
}

func (s *server) handleCliAuthComplete(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	var body struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	session := s.store.CreateSession(user.ID)
	if !s.cliAuth.approve(body.SessionID, session.Token) {
		writeError(w, http.StatusBadRequest, "invalid or expired cli auth session")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}
