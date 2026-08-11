package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type server struct {
	store         *Store
	pocketBase    *pocketBaseManager
	staticServers *staticServerManager
	runtimeRoot   string
	cliAuth       *cliAuthManager
	pbSso         *pbSsoManager
}

func main() {
	runtimeRoot := getEnv("CONTROL_PLANE_RUNTIME_ROOT", defaultRuntimeRoot())
	if err := os.MkdirAll(runtimeRoot, os.ModePerm); err != nil {
		log.Fatalf("failed to create runtime root: %v", err)
	}

	srv := &server{
		store:         NewStore(filepath.Join(runtimeRoot, "state.json")),
		pocketBase:    newPocketBaseManager(runtimeRoot),
		staticServers: newStaticServerManager(),
		runtimeRoot:   runtimeRoot,
		cliAuth:       newCliAuthManager(),
		pbSso:         newPbSsoManager(),
	}

	startAutoDeployPoller(srv.store, srv.pocketBase, srv.staticServers, srv.runtimeRoot)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/register", srv.handleAuthRegister)
	mux.HandleFunc("POST /api/auth/login", srv.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", srv.requireAuth(srv.handleAuthLogout))
	mux.HandleFunc("GET /api/auth/me", srv.requireAuth(srv.handleAuthMe))
	mux.HandleFunc("POST /api/auth/verify", srv.handleAuthVerify)
	mux.HandleFunc("POST /api/auth/resend-verification", srv.handleAuthResendVerification)

	mux.HandleFunc("GET /api/platform/smtp-config", srv.handleGetPlatformSMTPConfig)
	mux.HandleFunc("PUT /api/platform/smtp-config", srv.handlePutPlatformSMTPConfig)

	mux.HandleFunc("POST /api/auth/cli/start", srv.handleCliAuthStart)
	mux.HandleFunc("GET /api/auth/cli/poll", srv.handleCliAuthPoll)
	mux.HandleFunc("POST /api/auth/cli/complete", srv.requireAuth(srv.handleCliAuthComplete))

	mux.HandleFunc("POST /api/projects", srv.requireAuth(srv.handleCreateProject))
	mux.HandleFunc("GET /api/projects", srv.requireAuth(srv.handleListProjects))
	mux.HandleFunc("GET /api/projects/{id}", srv.requireAuth(srv.handleGetProject))
	mux.HandleFunc("DELETE /api/projects/{id}", srv.requireAuth(srv.handleDeleteProject))
	mux.HandleFunc("GET /api/projects/{id}/services", srv.requireAuth(srv.handleListProjectServices))

	mux.HandleFunc("POST /api/services", srv.requireAuth(srv.handleCreateService))
	mux.HandleFunc("GET /api/services/{id}", srv.requireAuth(srv.handleGetService))

	mux.HandleFunc("POST /api/deployments", srv.requireAuth(srv.handleCreateDeployment))
	mux.HandleFunc("GET /api/deployments/{id}", srv.requireAuth(srv.handleGetDeployment))
	mux.HandleFunc("POST /api/deployments/{id}/revert", srv.requireAuth(srv.handleRevertDeployment))
	mux.HandleFunc("GET /api/services/{id}/deployments", srv.requireAuth(srv.handleListServiceDeployments))

	mux.HandleFunc("/api/projects/{id}/backend/{rest...}", srv.requireAuth(srv.handleBackendProxy))
	mux.HandleFunc("POST /api/projects/{id}/pocketbase-sso", srv.requireAuth(srv.handlePocketBaseSSO))
	mux.HandleFunc("GET /api/pb-sso/{sid}", srv.handlePbSsoConsume)

	mux.HandleFunc("GET /api/platform/github-config", srv.handleGetPlatformGithubConfig)
	mux.HandleFunc("PUT /api/platform/github-config", srv.handlePutPlatformGithubConfig)
	mux.HandleFunc("GET /api/github/oauth-url", srv.handleGithubOAuthURL)
	mux.HandleFunc("POST /api/github/oauth/exchange", srv.handleGithubOAuthExchange)
	mux.HandleFunc("GET /api/github/oauth/repositories", srv.handleGithubRepositories)

	addr := getEnv("CONTROL_PLANE_LISTEN_ADDR", "127.0.0.1:5035")
	log.Printf("ControlPlane listening on http://%s (runtime root: %s)", addr, runtimeRoot)
	log.Fatal(http.ListenAndServe(addr, withCORS(mux)))
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) handleCreateProject(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	project := s.store.CreateProject(body.Name, user.ID)

	instance, err := s.pocketBase.EnsureRunning(project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "pocketbase startup failed: "+err.Error())
		return
	}
	s.store.SetProjectPocketBase(project.ID, instance)

	writeJSON(w, http.StatusCreated, project)
}

func (s *server) handleListProjects(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	writeJSON(w, http.StatusOK, s.store.ListProjectsByOwner(user.ID))
}

func (s *server) handleGetProject(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	project, ok := s.requireProjectOwner(user, r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	writeJSON(w, http.StatusOK, project)
}

// handleDeleteProject tears down everything a project owns - its PocketBase
// process/data, each service's live static file server, and their build
// output on disk - before removing the project itself from the store.
func (s *server) handleDeleteProject(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	project, ok := s.requireProjectOwner(user, r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	// Removing the project from the store is the only part that must happen
	// before responding - it's what makes the project actually gone (and
	// what every other read, e.g. the dashboard list, is based on).
	removedServices := s.store.DeleteProject(project.ID)

	// Stopping the live process/listener is cheap, so do it inline too -
	// otherwise a just-deleted project's PocketBase or static server would
	// keep running (and serving traffic) until the background cleanup below
	// gets to it.
	for _, service := range removedServices {
		s.staticServers.Stop(service.ID)
	}
	s.pocketBase.Stop(project.ID)

	// Deleting a service's build output can mean removing a full
	// node_modules tree (thousands of files) - synchronously in this
	// handler, that made every delete visibly hang for several seconds, and
	// made bulk/delete-all (which fire these requests concurrently) grind
	// the disk even harder. The project is already gone from the store by
	// this point, so the actual disk cleanup can safely happen in the
	// background after the response goes out.
	go func() {
		for _, service := range removedServices {
			_ = os.RemoveAll(filepath.Join(s.runtimeRoot, "services", service.ID))
		}
		if project.PocketBase != nil {
			_ = os.RemoveAll(filepath.Dir(project.PocketBase.DataDir))
		}
	}()

	w.WriteHeader(http.StatusNoContent)
}

// handleListProjectServices lists the services (and their currently served
// running instance, via Service.PublicURL) for a project, so the dashboard
// can show what's live without walking through the create-project wizard.
//
// Plain listing (e.g. the dashboard showing every project's status at once)
// never revives anything - with many projects, checking/reviving each one
// just to render the list would mean keeping every project's PocketBase and
// static server running permanently. Passing ?revive=1 (done when the user
// actually opens one specific project) additionally brings that project's
// services back up on demand if they aren't already being served, which
// matters after a backend restart drops all in-memory static file servers.
func (s *server) handleListProjectServices(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	project, ok := s.requireProjectOwner(user, r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	services := s.store.ListServicesByProject(project.ID)

	if r.URL.Query().Get("revive") == "1" && len(services) > 0 {
		if _, err := s.pocketBase.EnsureRunning(project); err != nil {
			writeError(w, http.StatusInternalServerError, "pocketbase startup failed: "+err.Error())
			return
		}
		for _, service := range services {
			reviveServiceIfNeeded(s.store, s.staticServers, service)
		}
		services = s.store.ListServicesByProject(project.ID)
	}

	writeJSON(w, http.StatusOK, services)
}

func (s *server) handleCreateService(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	var body struct {
		ProjectID         string `json:"projectId"`
		Name              string `json:"name"`
		RepoURL           string `json:"repoUrl"`
		Branch            string `json:"branch"`
		RootDirectory     string `json:"rootDirectory"`
		GitHubAccessToken string `json:"githubAccessToken"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	if _, ok := s.requireProjectOwner(user, body.ProjectID); !ok {
		writeError(w, http.StatusBadRequest, "project not found")
		return
	}
	if strings.TrimSpace(body.RepoURL) == "" {
		writeError(w, http.StatusBadRequest, "repoUrl is required")
		return
	}

	service := s.store.CreateService(body.ProjectID, body.Name, body.RepoURL, body.Branch, body.RootDirectory, body.GitHubAccessToken)
	writeJSON(w, http.StatusCreated, service)
}

// requireServiceOwner resolves a service and confirms user owns its project -
// services don't carry an owner directly, ownership is derived transitively.
func (s *server) requireServiceOwner(user *PlatformUser, serviceID string) (*Service, bool) {
	service, ok := s.store.GetService(serviceID)
	if !ok {
		return nil, false
	}
	if _, ok := s.requireProjectOwner(user, service.ProjectID); !ok {
		return nil, false
	}
	return service, true
}

func (s *server) handleGetService(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	service, ok := s.requireServiceOwner(user, r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "service not found")
		return
	}
	writeJSON(w, http.StatusOK, service)
}

func (s *server) handleCreateDeployment(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	var body struct {
		ServiceID string `json:"serviceId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	service, ok := s.requireServiceOwner(user, body.ServiceID)
	if !ok {
		writeError(w, http.StatusBadRequest, "service not found")
		return
	}

	project, ok := s.store.GetProject(service.ProjectID)
	if !ok {
		writeError(w, http.StatusBadRequest, "project not found")
		return
	}

	deployment := triggerDeployment(s.store, s.pocketBase, s.staticServers, s.runtimeRoot, service, project)
	writeJSON(w, http.StatusCreated, deployment)
}

func (s *server) handleGetDeployment(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	deployment, ok := s.store.GetDeployment(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	if _, ok := s.requireServiceOwner(user, deployment.ServiceID); !ok {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	writeJSON(w, http.StatusOK, deployment)
}

func (s *server) handleListServiceDeployments(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	service, ok := s.requireServiceOwner(user, r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "service not found")
		return
	}
	writeJSON(w, http.StatusOK, s.store.ListDeploymentsByService(service.ID))
}

// handleRevertDeployment re-serves an earlier, already-built deployment for
// its service instead of running a fresh git clone / npm build. It records
// the revert as a new deployment entry so it shows up in history and is
// itself subject to the same retention pruning.
func (s *server) handleRevertDeployment(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	target, ok := s.store.GetDeployment(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	service, ok := s.requireServiceOwner(user, target.ServiceID)
	if !ok {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}

	if err := revertDeployment(s.store, s.staticServers, service, target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	reverted := s.store.CreateRevertDeployment(service.ID, target.BuildDir, target.CommitSHA, target.CommitMessage)
	writeJSON(w, http.StatusCreated, reverted)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "request body is required")
		return false
	}
	defer r.Body.Close()

	if err := json.NewDecoder(r.Body).Decode(dest); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}

func getEnv(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func defaultRuntimeRoot() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(`D:\`, "Test", "controlplane-runtimes")
	}
	return filepath.Join(os.TempDir(), "controlplane-runtimes")
}
