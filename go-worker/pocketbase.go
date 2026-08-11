package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const pocketBaseVersion = "0.39.4"

// superuserTokenTTL is deliberately shorter than PocketBase's own token expiry -
// proactively refreshing before it goes stale is simpler than reacting to a 401.
const superuserTokenTTL = 50 * time.Minute

type superuserAuth struct {
	token    string
	issuedAt time.Time
}

type pocketBaseManager struct {
	runtimeRoot string
	binaryPath  string
	mu          sync.Mutex
	processes   map[string]*exec.Cmd // projectID -> running pocketbase process

	tokensMu        sync.Mutex
	superuserTokens map[string]*superuserAuth // projectID -> cached superuser token
}

func newPocketBaseManager(runtimeRoot string) *pocketBaseManager {
	return &pocketBaseManager{
		runtimeRoot:     runtimeRoot,
		processes:       map[string]*exec.Cmd{},
		superuserTokens: map[string]*superuserAuth{},
	}
}

// SuperuserToken returns a cached PocketBase superuser auth token for the
// project, re-authenticating with the stored admin credentials when missing
// or stale. Callers (the backend proxy) never see instance.AdminPassword.
func (m *pocketBaseManager) SuperuserToken(instance *PocketBaseInstance, projectID string) (string, error) {
	m.tokensMu.Lock()
	cached, ok := m.superuserTokens[projectID]
	m.tokensMu.Unlock()
	if ok && time.Since(cached.issuedAt) < superuserTokenTTL {
		return cached.token, nil
	}

	token, _, err := authenticatePocketBaseSuperuser(instance)
	if err != nil {
		return "", err
	}

	m.tokensMu.Lock()
	m.superuserTokens[projectID] = &superuserAuth{token: token, issuedAt: time.Now()}
	m.tokensMu.Unlock()

	return token, nil
}

// authenticatePocketBaseSuperuser does a fresh (uncached) superuser login and
// returns both the token and the raw record JSON - used by callers that need
// the record too (e.g. the PocketBase admin UI SSO bridge), unlike
// SuperuserToken's cached, token-only fast path used by the backend proxy.
func authenticatePocketBaseSuperuser(instance *PocketBaseInstance) (string, json.RawMessage, error) {
	body, err := json.Marshal(map[string]string{
		"identity": instance.AdminEmail,
		"password": instance.AdminPassword,
	})
	if err != nil {
		return "", nil, err
	}

	response, err := http.Post(
		instance.URL+"/api/collections/_superusers/auth-with-password",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return "", nil, fmt.Errorf("pocketbase superuser auth failed: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(response.Body)
		return "", nil, fmt.Errorf("pocketbase superuser auth failed: %s: %s", response.Status, string(respBody))
	}

	var payload struct {
		Token  string          `json:"token"`
		Record json.RawMessage `json:"record"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", nil, fmt.Errorf("invalid pocketbase superuser auth response: %w", err)
	}

	return payload.Token, payload.Record, nil
}

// EnsureRunning starts (or restarts, if the process died after a server restart)
// a dedicated PocketBase instance for the given project and returns its connection info.
func (m *pocketBaseManager) EnsureRunning(project *Project) (*PocketBaseInstance, error) {
	binaryPath, err := m.ensureBinary()
	if err != nil {
		return nil, err
	}

	if project.PocketBase != nil && m.isAlive(project.ID) {
		return project.PocketBase, nil
	}

	var instance *PocketBaseInstance
	if project.PocketBase != nil {
		instance = project.PocketBase
	} else {
		port, err := freePort()
		if err != nil {
			return nil, fmt.Errorf("allocating port failed: %w", err)
		}
		// Held until this function returns, by which point the pocketbase
		// process has either bound the port itself (so the OS now guards
		// it) or failed to start - either way the reservation has done its
		// job of stopping a concurrent EnsureRunning call (e.g. another
		// project being created at the same time) from being handed the
		// same port number.
		defer releasePort(port)

		// pb_hooks is auto-discovered by PocketBase as a sibling of --dir, so the
		// data dir must live in its own per-project folder to keep hooks isolated.
		dataDir := filepath.Join(m.runtimeRoot, "pocketbase", project.ID, "pb_data")
		if err := os.MkdirAll(dataDir, os.ModePerm); err != nil {
			return nil, fmt.Errorf("creating pocketbase data dir failed: %w", err)
		}

		instance = &PocketBaseInstance{
			Port:          port,
			URL:           fmt.Sprintf("http://127.0.0.1:%d", port),
			AdminEmail:    fmt.Sprintf("admin-%s@controlplane.local", project.ID[:8]),
			AdminPassword: randomPassword(),
			DataDir:       dataDir,
		}

		if err := runCommand(binaryPath, []string{
			"superuser", "upsert", instance.AdminEmail, instance.AdminPassword,
			"--dir", instance.DataDir,
		}); err != nil {
			return nil, fmt.Errorf("creating pocketbase admin failed: %w", err)
		}
	}

	if err := m.start(project.ID, binaryPath, instance); err != nil {
		return nil, err
	}

	if err := waitForHTTP(instance.URL+"/api/health", 30*time.Second); err != nil {
		return nil, fmt.Errorf("pocketbase did not become healthy: %w", err)
	}

	return instance, nil
}

// HooksDir returns where PocketBase looks for user-defined JS hooks (pb_hooks),
// which it auto-discovers as a sibling of the data directory.
func HooksDir(instance *PocketBaseInstance) string {
	return filepath.Join(filepath.Dir(instance.DataDir), "pb_hooks")
}

// PublicDir returns where we place static files for PocketBase to serve
// (pb_public), as a sibling of the data directory. Unlike HooksDir, PocketBase
// does NOT auto-discover this path - m.start passes it explicitly via
// --publicDir, since that flag's own default is cwd-relative, not --dir-relative.
func PublicDir(instance *PocketBaseInstance) string {
	return filepath.Join(filepath.Dir(instance.DataDir), "pb_public")
}

// Restart kills the running PocketBase process for a project (if any) and starts
// a fresh one against the same data dir/port. Needed after pb_hooks change, since
// PocketBase's --hooksWatch auto-reload has no effect on Windows.
func (m *pocketBaseManager) Restart(project *Project) error {
	if project.PocketBase == nil {
		return fmt.Errorf("project has no pocketbase instance to restart")
	}

	m.tokensMu.Lock()
	delete(m.superuserTokens, project.ID)
	m.tokensMu.Unlock()

	binaryPath, err := m.ensureBinary()
	if err != nil {
		return err
	}

	m.mu.Lock()
	if cmd, ok := m.processes[project.ID]; ok && cmd.Process != nil {
		_ = cmd.Process.Kill()
		delete(m.processes, project.ID)
	}
	m.mu.Unlock()

	time.Sleep(300 * time.Millisecond) // let the OS release the port before rebinding

	if err := m.start(project.ID, binaryPath, project.PocketBase); err != nil {
		return err
	}

	return waitForHTTP(project.PocketBase.URL+"/api/health", 30*time.Second)
}

func (m *pocketBaseManager) start(projectID, binaryPath string, instance *PocketBaseInstance) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if existing, ok := m.processes[projectID]; ok && existing.Process != nil {
		if existing.ProcessState == nil {
			return nil // already running
		}
	}

	// --publicDir must be passed explicitly: unlike --hooksDir (which
	// PocketBase auto-resolves as a sibling of --dir), --publicDir's flag
	// default is the literal string "./pb_public", resolved relative to this
	// process's own working directory rather than --dir - so without this,
	// static files placed via PublicDir(instance) (e.g. the PocketBase admin
	// SSO bridge page) 404 no matter what's actually on disk.
	cmd := exec.Command(binaryPath, "serve",
		"--http", fmt.Sprintf("127.0.0.1:%d", instance.Port),
		"--dir", instance.DataDir,
		"--publicDir", PublicDir(instance),
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting pocketbase failed: %w", err)
	}

	m.processes[projectID] = cmd
	log.Printf("pocketbase started for project %s on port %d (pid %d)", projectID, instance.Port, cmd.Process.Pid)

	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		delete(m.processes, projectID)
		m.mu.Unlock()
	}()

	return nil
}

// Stop kills the running PocketBase process for a project (if any) and drops
// its cached superuser token, e.g. when the project itself is deleted. The
// data directory on disk is removed separately by the caller.
func (m *pocketBaseManager) Stop(projectID string) {
	m.mu.Lock()
	if cmd, ok := m.processes[projectID]; ok && cmd.Process != nil {
		_ = cmd.Process.Kill()
		delete(m.processes, projectID)
	}
	m.mu.Unlock()

	m.tokensMu.Lock()
	delete(m.superuserTokens, projectID)
	m.tokensMu.Unlock()
}

func (m *pocketBaseManager) isAlive(projectID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cmd, ok := m.processes[projectID]
	return ok && cmd.Process != nil && cmd.ProcessState == nil
}

func (m *pocketBaseManager) ensureBinary() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.binaryPath != "" {
		return m.binaryPath, nil
	}

	if override := strings.TrimSpace(os.Getenv("POCKETBASE_BIN")); override != "" {
		m.binaryPath = override
		return m.binaryPath, nil
	}

	binDir := filepath.Join(m.runtimeRoot, "bin")
	if err := os.MkdirAll(binDir, os.ModePerm); err != nil {
		return "", err
	}

	binaryName := "pocketbase"
	if runtime.GOOS == "windows" {
		binaryName = "pocketbase.exe"
	}
	binaryPath := filepath.Join(binDir, binaryName)

	if fileExists(binaryPath) {
		m.binaryPath = binaryPath
		return binaryPath, nil
	}

	if err := downloadPocketBase(binaryPath); err != nil {
		return "", err
	}

	m.binaryPath = binaryPath
	return binaryPath, nil
}

func downloadPocketBase(destPath string) error {
	osName := map[string]string{"windows": "windows", "linux": "linux", "darwin": "darwin"}[runtime.GOOS]
	archName := map[string]string{"amd64": "amd64", "arm64": "arm64"}[runtime.GOARCH]
	if osName == "" || archName == "" {
		return fmt.Errorf("unsupported platform %s/%s for pocketbase auto-download", runtime.GOOS, runtime.GOARCH)
	}

	assetName := fmt.Sprintf("pocketbase_%s_%s_%s.zip", pocketBaseVersion, osName, archName)
	url := fmt.Sprintf("https://github.com/pocketbase/pocketbase/releases/download/v%s/%s", pocketBaseVersion, assetName)

	log.Printf("downloading pocketbase from %s", url)

	tmpZip := destPath + ".download.zip"
	if err := downloadFile(url, tmpZip); err != nil {
		return fmt.Errorf("downloading pocketbase failed: %w", err)
	}
	defer os.Remove(tmpZip)

	if err := extractBinaryFromZip(tmpZip, filepath.Base(destPath), destPath); err != nil {
		return fmt.Errorf("extracting pocketbase failed: %w", err)
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(destPath, 0o755); err != nil {
			return err
		}
	}

	return nil
}

func downloadFile(url, destPath string) error {
	client := &http.Client{Timeout: 2 * time.Minute}
	response, err := client.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", response.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, response.Body)
	return err
}

func extractBinaryFromZip(zipPath, entryName, destPath string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if !strings.EqualFold(filepath.Base(file.Name), entryName) {
			continue
		}

		src, err := file.Open()
		if err != nil {
			return err
		}
		defer src.Close()

		dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		defer dst.Close()

		_, err = io.Copy(dst, src)
		return err
	}

	return fmt.Errorf("binary %s not found in archive", entryName)
}

// reservedPorts tracks ports handed out by freePort that haven't been
// released yet, e.g. via releasePort. PocketBase runs as an external
// process, so unlike the static file server (which can just keep holding
// its own listener open until it's ready to serve), freePort here still has
// to close its probe listener before the pocketbase binary can bind the
// same port itself - reservedPorts closes the resulting window for
// concurrent callers *within this backend process* (e.g. two projects being
// created around the same time), which is what actually caused two
// services/instances to end up sharing one port in practice.
var (
	reservedPortsMu sync.Mutex
	reservedPorts   = map[int]bool{}
)

func freePort() (int, error) {
	reservedPortsMu.Lock()
	defer reservedPortsMu.Unlock()

	for attempt := 0; attempt < 20; attempt++ {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, err
		}
		port := listener.Addr().(*net.TCPAddr).Port
		listener.Close()

		if !reservedPorts[port] {
			reservedPorts[port] = true
			return port, nil
		}
	}
	return 0, fmt.Errorf("could not find a free port after 20 attempts")
}

// releasePort drops a port's reservation once it's either actually bound
// (the OS itself now guards it) or the caller gave up on using it.
func releasePort(port int) {
	reservedPortsMu.Lock()
	defer reservedPortsMu.Unlock()
	delete(reservedPorts, port)
}

func waitForHTTP(url string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 3 * time.Second}

	for {
		response, err := client.Get(url)
		if err == nil {
			response.Body.Close()
			if response.StatusCode < 500 {
				return nil
			}
		}

		if time.Now().After(deadline) {
			if err != nil {
				return err
			}
			return fmt.Errorf("not healthy before timeout")
		}

		time.Sleep(500 * time.Millisecond)
	}
}

func randomPassword() string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return "Pw_" + hex.EncodeToString(buf)
}
