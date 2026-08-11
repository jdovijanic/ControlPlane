package main

import (
	"bytes"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// staticServerManager serves the built frontend assets for each service on a
// dedicated, stable port. Redeploys swap the served directory without
// dropping the listener, so the public URL for a service never changes.
type staticServerManager struct {
	mu       sync.Mutex
	handlers map[string]*swappableHandler
	ports    map[string]int
	servers  map[string]*http.Server
}

type swappableHandler struct {
	current      atomic.Pointer[http.Handler]
	deploymentID atomic.Pointer[string]
}

// liveReloadDeploymentIDPath is polled by the small script injected into
// index.html (see spaFileHandler) so an already-open tab notices a deploy or
// revert swapped the served build and reloads itself - without that, the tab
// would keep showing whatever was live when it was first opened, since the
// URL itself never changes across deploys/reverts.
const liveReloadDeploymentIDPath = "/__controlplane/deployment-id"

func (h *swappableHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == liveReloadDeploymentIDPath {
		id := ""
		if p := h.deploymentID.Load(); p != nil {
			id = *p
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(id))
		return
	}

	handler := h.current.Load()
	if handler == nil {
		http.Error(w, "not deployed yet", http.StatusServiceUnavailable)
		return
	}
	(*handler).ServeHTTP(w, r)
}

func newStaticServerManager() *staticServerManager {
	return &staticServerManager{
		handlers: map[string]*swappableHandler{},
		ports:    map[string]int{},
		servers:  map[string]*http.Server{},
	}
}

// IsAlive reports whether a service currently has a live static file
// listener. This is in-memory only, so it's false for every service right
// after the backend process restarts, even if state.json still records the
// service as running - that's the signal reviveServiceIfNeeded uses to know
// a service needs to be re-served.
func (m *staticServerManager) IsAlive(serviceID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.ports[serviceID]
	return ok
}

// Stop shuts down a service's static file listener (if one is running), e.g.
// when its project is deleted. Safe to call even if nothing is listening.
func (m *staticServerManager) Stop(serviceID string) {
	m.mu.Lock()
	server, ok := m.servers[serviceID]
	delete(m.servers, serviceID)
	delete(m.handlers, serviceID)
	delete(m.ports, serviceID)
	m.mu.Unlock()

	if ok {
		_ = server.Close()
	}
}

func (m *staticServerManager) ServeDirectory(serviceID, dir, deploymentID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	handler := spaFileHandler(dir)

	if port, ok := m.ports[serviceID]; ok {
		m.handlers[serviceID].current.Store(&handler)
		m.handlers[serviceID].deploymentID.Store(&deploymentID)
		return port, nil
	}

	// Listen (rather than just probing a port and closing it, like freePort
	// does) so the port is genuinely reserved the instant we know its
	// number. Probing-then-closing left a window between "we picked port X"
	// and "we actually bound port X" - a concurrent deploy for a different
	// service could pick the same just-freed port in that window, and
	// whichever server won the bind would silently end up serving both
	// services' traffic on it (the loser's ListenAndServe error was
	// discarded). Serving directly on the listener we already hold closes
	// that window entirely.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port

	swappable := &swappableHandler{}
	swappable.current.Store(&handler)
	swappable.deploymentID.Store(&deploymentID)
	m.handlers[serviceID] = swappable
	m.ports[serviceID] = port

	server := &http.Server{
		Handler: swappable,
	}
	m.servers[serviceID] = server

	go func() {
		_ = server.Serve(listener)
	}()

	return port, nil
}

// liveReloadScript polls liveReloadDeploymentIDPath and reloads the page the
// first time it sees that value change - i.e. whenever this service gets a
// new deploy or a revert, every open tab catches up within a few seconds on
// its own, with no user action needed.
const liveReloadScript = `<script>(function(){var last=null;setInterval(function(){fetch(%q,{cache:'no-store'}).then(function(r){return r.text()}).then(function(id){if(last===null){last=id;return}if(id&&id!==last){window.location.reload()}}).catch(function(){})},3000)})();</script>`

// spaFileHandler serves static files from dir, falling back to index.html
// for unknown paths so client-side routers (react-router etc.) keep working.
func spaFileHandler(dir string) http.Handler {
	fileServer := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath := filepath.Join(dir, filepath.Clean(r.URL.Path))
		servingIndex := r.URL.Path == "/" || r.URL.Path == "/index.html"
		if !fileExists(requestedPath) {
			r.URL.Path = "/"
			servingIndex = true
		}
		if servingIndex {
			// index.html must always be revalidated - a deploy or revert swaps
			// which build serves the same URL, and index.html is the only file
			// referencing the new build's content-hashed asset filenames. Letting
			// the browser cache it would mean redeploys/reverts silently don't
			// show up until the user manually clears their cache.
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			serveIndexWithLiveReload(w, dir)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func serveIndexWithLiveReload(w http.ResponseWriter, dir string) {
	data, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		http.Error(w, "index.html not found", http.StatusNotFound)
		return
	}

	script := []byte(fmt.Sprintf(liveReloadScript, liveReloadDeploymentIDPath))
	if idx := bytes.LastIndex(data, []byte("</body>")); idx != -1 {
		merged := make([]byte, 0, len(data)+len(script))
		merged = append(merged, data[:idx]...)
		merged = append(merged, script...)
		merged = append(merged, data[idx:]...)
		data = merged
	} else {
		data = append(data, script...)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// triggerDeployment creates a deployment record and runs it in the
// background, exactly like the POST /api/deployments handler - shared with
// the auto-deploy poller (autodeploy.go) so a push-triggered deploy behaves
// identically to a manually-triggered one.
func triggerDeployment(store *Store, pocketBase *pocketBaseManager, staticServers *staticServerManager, runtimeRoot string, service *Service, project *Project) *Deployment {
	deployment, created := store.CreateDeployment(service.ID)
	if !created {
		// A deployment for this service is already queued or running (e.g.
		// the auto-deploy poller and a manual click raced each other) -
		// don't start a second one for the same commit.
		return deployment
	}

	go func() {
		store.UpdateDeploymentStatus(deployment.ID, "running", "")

		if err := runDeployment(store, pocketBase, staticServers, runtimeRoot, deployment, service, project); err != nil {
			log.Printf("deployment %s failed: %v", deployment.ID, err)
			store.UpdateDeploymentStatus(deployment.ID, "failed", err.Error())
			return
		}

		store.UpdateDeploymentStatus(deployment.ID, "success", "")
	}()

	return deployment
}

func runDeployment(store *Store, pocketBase *pocketBaseManager, staticServers *staticServerManager, runtimeRoot string, deployment *Deployment, service *Service, project *Project) error {
	pbInstance, err := pocketBase.EnsureRunning(project)
	if err != nil {
		return fmt.Errorf("pocketbase startup failed: %w", err)
	}

	// Each deployment builds into its own directory (keyed by deployment ID)
	// rather than a shared per-service path, so earlier builds survive later
	// deploys and can be reverted to.
	sourceDir := filepath.Join(runtimeRoot, "services", service.ID, "builds", deployment.ID, "source")
	if err := os.RemoveAll(sourceDir); err != nil {
		return fmt.Errorf("cleanup failed: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(sourceDir), os.ModePerm); err != nil {
		return err
	}

	if err := runCommand("git", []string{"clone", "--branch", service.Branch, "--single-branch", "--depth", "1", service.RepoURL, sourceDir}); err != nil {
		return fmt.Errorf("git clone failed: %w", err)
	}

	// Recorded so the auto-deploy poller (autodeploy.go) knows this commit is
	// already deployed and doesn't immediately re-trigger on it.
	if commitSHA, err := runCommandInOutput(sourceDir, "git", []string{"rev-parse", "HEAD"}); err == nil {
		store.SetServiceLastSeenCommit(service.ID, commitSHA)
		commitMessage, _ := runCommandInOutput(sourceDir, "git", []string{"log", "-1", "--pretty=%s"})
		store.SetDeploymentCommit(deployment.ID, commitSHA, commitMessage)
	}

	hooksChanged, hooksCount, err := syncProjectHooks(pbInstance, sourceDir)
	if err != nil {
		return fmt.Errorf("syncing pocketbase hooks failed: %w", err)
	}
	store.SetServiceHooks(service.ID, hooksCount)
	if hooksChanged {
		if err := pocketBase.Restart(project); err != nil {
			return fmt.Errorf("restarting pocketbase after hooks update failed: %w", err)
		}
	}

	workingDir := sourceDir
	if trimmed := strings.TrimSpace(service.RootDirectory); trimmed != "" && trimmed != "." {
		workingDir = filepath.Join(sourceDir, trimmed)
	}

	if !dirExists(workingDir) {
		return fmt.Errorf("root directory does not exist in repo: %s", service.RootDirectory)
	}

	if err := writePocketBaseEnvFile(workingDir, pbInstance.URL); err != nil {
		return fmt.Errorf("writing .env failed: %w", err)
	}

	if !fileExists(filepath.Join(workingDir, "package.json")) {
		return fmt.Errorf("no package.json found in %s - expected a frontend project", service.RootDirectory)
	}

	if err := runCommandIn(workingDir, "npm", []string{"install"}); err != nil {
		return fmt.Errorf("npm install failed: %w", err)
	}

	if err := runCommandIn(workingDir, "npm", []string{"run", "build"}); err != nil {
		return fmt.Errorf("npm run build failed: %w", err)
	}

	buildDir, err := locateBuildOutput(workingDir)
	if err != nil {
		return err
	}
	store.SetDeploymentBuildDir(deployment.ID, buildDir)

	port, err := staticServers.ServeDirectory(service.ID, buildDir, deployment.ID)
	if err != nil {
		return fmt.Errorf("serving build output failed: %w", err)
	}

	publicURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	store.SetServiceRuntime(service.ID, port, publicURL)

	return nil
}

// revertDeployment re-serves a previous deployment's already-built assets for
// a service, without repeating the git clone / npm build. The target must be
// a deployment that finished successfully and still has its build on disk
// (see maxDeploymentsPerService retention in state.go).
func revertDeployment(store *Store, staticServers *staticServerManager, service *Service, target *Deployment) error {
	if target.Status != "success" {
		return fmt.Errorf("deployment %s did not succeed, cannot revert to it", target.ID)
	}
	if target.BuildDir == "" || !dirExists(target.BuildDir) {
		return fmt.Errorf("build output for deployment %s is no longer available", target.ID)
	}

	port, err := staticServers.ServeDirectory(service.ID, target.BuildDir, target.ID)
	if err != nil {
		return fmt.Errorf("serving build output failed: %w", err)
	}

	publicURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	store.SetServiceRuntime(service.ID, port, publicURL)
	return nil
}

// reviveServiceIfNeeded re-serves a service's last successful build on
// demand, if it isn't already being served. staticServerManager only tracks
// listeners in memory, so after the backend process restarts, every
// service's static file server is gone even though state.json still records
// it as running - the next time someone actually opens that project, this
// brings it back instead of leaving Service.PublicURL pointing at a dead
// port. Deliberately NOT called for every service on startup or on every
// dashboard listing: with many projects, eagerly reviving all of them would
// mean keeping a PocketBase process + static server running for projects
// nobody is currently looking at.
func reviveServiceIfNeeded(store *Store, staticServers *staticServerManager, service *Service) {
	if service.PublicURL == "" || staticServers.IsAlive(service.ID) {
		return
	}

	var target *Deployment
	for _, deployment := range store.ListDeploymentsByService(service.ID) {
		if deployment.Status == "success" && deployment.BuildDir != "" && dirExists(deployment.BuildDir) {
			target = deployment
			break
		}
	}
	if target == nil {
		return
	}

	port, err := staticServers.ServeDirectory(service.ID, target.BuildDir, target.ID)
	if err != nil {
		log.Printf("failed to revive service %s: %v", service.ID, err)
		return
	}
	store.SetServiceRuntime(service.ID, port, fmt.Sprintf("http://127.0.0.1:%d", port))
}

// writePocketBaseEnvFile points the most common frontend build tools at the
// project's PocketBase instance so the deployed app can reach its backend.
func writePocketBaseEnvFile(workingDir, pocketBaseURL string) error {
	content := strings.Join([]string{
		"VITE_POCKETBASE_URL=" + pocketBaseURL,
		"REACT_APP_POCKETBASE_URL=" + pocketBaseURL,
		"NEXT_PUBLIC_POCKETBASE_URL=" + pocketBaseURL,
		"PUBLIC_POCKETBASE_URL=" + pocketBaseURL,
		"POCKETBASE_URL=" + pocketBaseURL,
		"",
	}, "\n")

	return os.WriteFile(filepath.Join(workingDir, ".env"), []byte(content), 0o644)
}

// syncProjectHooks mirrors the repo's pb_hooks/ folder (if any) into the
// project's PocketBase hooks directory, so users can write their own backend
// logic (custom routes, record hooks, etc.) as plain PocketBase JS hooks.
// It returns whether the hooks directory's contents actually changed (since
// PocketBase needs a restart to pick up hook changes on Windows) and how many
// hook files are now active.
func syncProjectHooks(instance *PocketBaseInstance, sourceDir string) (bool, int, error) {
	repoHooksDir := filepath.Join(sourceDir, "pb_hooks")
	hooksDir := HooksDir(instance)

	hadHooks := dirHasFiles(hooksDir)
	hasRepoHooks := dirExists(repoHooksDir)

	if err := os.RemoveAll(hooksDir); err != nil {
		return false, 0, err
	}

	if hasRepoHooks {
		if err := copyDir(repoHooksDir, hooksDir); err != nil {
			return false, 0, err
		}
	}

	return hadHooks || hasRepoHooks, countFiles(hooksDir), nil
}

func locateBuildOutput(workingDir string) (string, error) {
	candidates := []string{"dist", "build", "out"}
	for _, candidate := range candidates {
		dir := filepath.Join(workingDir, candidate)
		if dirExists(dir) {
			return dir, nil
		}
	}

	return "", fmt.Errorf("could not find a build output directory (tried: %s)", strings.Join(candidates, ", "))
}
