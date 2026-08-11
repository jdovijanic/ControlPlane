package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// pbSsoSession bridges a one-time PocketBase superuser login to a browser tab
// opened on the PocketBase instance's own origin (see handlePocketBaseSSO).
// Deliberately in-memory only, short-lived, and single-use - the same shape
// as cliAuthSession, just for logging into the PocketBase admin UI instead of
// the CLI.
type pbSsoSession struct {
	Token     string
	Record    json.RawMessage
	CreatedAt time.Time
}

const pbSsoSessionTTL = 60 * time.Second

type pbSsoManager struct {
	mu       sync.Mutex
	sessions map[string]*pbSsoSession
}

func newPbSsoManager() *pbSsoManager {
	return &pbSsoManager{sessions: map[string]*pbSsoSession{}}
}

func (m *pbSsoManager) create(token string, record json.RawMessage) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := newID()
	m.sessions[id] = &pbSsoSession{Token: token, Record: record, CreatedAt: time.Now()}
	return id
}

// consume returns and deletes a session - single-use, so a captured SSO link
// can't be replayed once the bridge page that was meant to use it already has.
func (m *pbSsoManager) consume(id string) (*pbSsoSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[id]
	if !ok {
		return nil, false
	}
	delete(m.sessions, id)
	if time.Since(session.CreatedAt) > pbSsoSessionTTL {
		return nil, false
	}
	return session, true
}

// pbSsoBridgeHTML is dropped into each project's pb_public dir (auto-served
// by PocketBase as static files, sibling of pb_hooks/pb_data) so it loads
// same-origin with the PocketBase admin UI - only same-origin JS is allowed
// to write to that origin's localStorage, which is how the admin UI decides
// it's already logged in. The admin dashboard's own auth store actually reads
// from "__pb_superusers__/_" (shape {token, record}) rather than the generic
// SDK default "pocketbase_auth" key ({token, model}) - confirmed by logging
// in manually once and inspecting localStorage. We write both since the
// legacy key is harmless and cheap insurance against version differences.
const pbSsoBridgeHTML = `<!doctype html>
<html><body>
<script>
(async () => {
  const params = new URLSearchParams(location.search)
  const sid = params.get('sid')
  const api = params.get('api')
  try {
    const res = await fetch(api + '/api/pb-sso/' + encodeURIComponent(sid))
    if (!res.ok) throw new Error('login link expired or already used')
    const { token, record } = await res.json()
    localStorage.setItem('__pb_superusers__/_', JSON.stringify({ token, record }))
    localStorage.setItem('pocketbase_auth', JSON.stringify({ token, model: record }))
    location.replace('/_/')
  } catch (err) {
    document.body.textContent = 'Auto-login failed (' + err.message + '). Open ' + location.origin + '/_/ and log in manually.'
  }
})()
</script>
</body></html>`

func writePbSsoBridgeFile(instance *PocketBaseInstance) error {
	dir := PublicDir(instance)
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "cp-sso.html"), []byte(pbSsoBridgeHTML), 0o644)
}

// handlePocketBaseSSO logs the caller straight into the project's PocketBase
// admin UI - it authenticates as the superuser server-side and hands back a
// one-time link, so the user never sees or types the generated admin password.
func (s *server) handlePocketBaseSSO(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	project, ok := s.requireProjectOwner(user, r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	instance, err := s.pocketBase.EnsureRunning(project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "pocketbase startup failed: "+err.Error())
		return
	}
	s.store.SetProjectPocketBase(project.ID, instance)

	token, record, err := authenticatePocketBaseSuperuser(instance)
	if err != nil {
		writeError(w, http.StatusBadGateway, "pocketbase auth failed: "+err.Error())
		return
	}

	if err := writePbSsoBridgeFile(instance); err != nil {
		writeError(w, http.StatusInternalServerError, "sso bridge setup failed: "+err.Error())
		return
	}

	sid := s.pbSso.create(token, record)
	apiURL := fmt.Sprintf("%s://%s", requestScheme(r), r.Host)
	writeJSON(w, http.StatusOK, map[string]string{
		"ssoUrl": fmt.Sprintf("%s/cp-sso.html?sid=%s&api=%s", instance.URL, sid, url.QueryEscape(apiURL)),
	})
}

// handlePbSsoConsume is intentionally unauthenticated (the single-use, 60s-TTL
// sid is itself the credential) since it's fetched cross-origin from the
// PocketBase instance's own origin, not from an authenticated ControlPlane tab.
func (s *server) handlePbSsoConsume(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	session, ok := s.pbSso.consume(r.PathValue("sid"))
	if !ok {
		writeError(w, http.StatusNotFound, "sso session not found or expired")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": session.Token, "record": session.Record})
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	return "http"
}
