package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// maxDeploymentsPerService caps how many deployment records are retained for
// a given service - older ones are pruned so state.json doesn't grow
// unbounded as services get redeployed repeatedly.
const maxDeploymentsPerService = 3

type PocketBaseInstance struct {
	Port          int    `json:"port"`
	URL           string `json:"url"`
	AdminEmail    string `json:"adminEmail"`
	AdminPassword string `json:"adminPassword"`
	DataDir       string `json:"dataDir"`
}

type Project struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	CreatedAt   time.Time           `json:"createdAt"`
	PocketBase  *PocketBaseInstance `json:"pocketBase,omitempty"`
	OwnerUserID string              `json:"ownerUserId"`
}

// PasswordHash is tagged normally (not "-") so it round-trips through the
// on-disk state.json store. API handlers must never serialize a PlatformUser
// directly to a response - build a sanitized {id, email, createdAt} map instead.
type PlatformUser struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"passwordHash"`
	CreatedAt     time.Time `json:"createdAt"`
	EmailVerified bool      `json:"emailVerified"`
}

// EmailVerificationToken is single-use and persisted (unlike cliAuthSession)
// since a user might not click the email link for a day or more.
type EmailVerificationToken struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Session struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Service struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"projectId"`
	Name          string    `json:"name"`
	RepoURL       string    `json:"repoUrl"`
	Branch        string    `json:"branch"`
	RootDirectory string    `json:"rootDirectory"`
	CreatedAt     time.Time `json:"createdAt"`
	Port          int       `json:"port,omitempty"`
	PublicURL     string    `json:"publicUrl,omitempty"`
	HooksActive   bool      `json:"hooksActive"`
	HooksCount    int       `json:"hooksCount,omitempty"`
	// GitHubAccessToken enables auto-deploy polling for this service (see
	// autodeploy.go) - only set when the service was created by picking a
	// repo through the GitHub OAuth flow, never exposed back to clients.
	GitHubAccessToken string `json:"-"`
	// LastSeenCommitSHA is the commit that's currently deployed (or being
	// deployed). The auto-deploy poller compares this against the branch's
	// latest commit and only triggers a new deployment when they differ.
	LastSeenCommitSHA string `json:"-"`
}

type Deployment struct {
	ID         string     `json:"id"`
	ServiceID  string     `json:"serviceId"`
	Status     string     `json:"status"` // queued, running, success, failed
	Error      string     `json:"error,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	// CommitSHA/CommitMessage identify what was actually deployed - set once
	// the repo is cloned, so history shows which commit each deployment ran.
	CommitSHA     string `json:"commitSha,omitempty"`
	CommitMessage string `json:"commitMessage,omitempty"`
	// BuildDir is where this deployment's built static assets live on disk,
	// set once the build succeeds. Kept around (instead of reusing one path
	// per service) so a previous deployment can be reverted to without
	// rebuilding it. Tagged normally (not "-") so it round-trips through
	// state.json - without that, every deployment's BuildDir resets to ""
	// on process restart, breaking both revert and revive (see
	// reviveServiceIfNeeded in deploy.go) even though the build output is
	// still sitting on disk. It's a local server-side path, not a secret,
	// so exposing it in API responses is fine.
	BuildDir string `json:"buildDir,omitempty"`
}

type GitHubConfig struct {
	OAuthClientID     string `json:"oauthClientId"`
	OAuthClientSecret string `json:"oauthClientSecret"`
}

type SMTPConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"fromAddress"`
}

func (c SMTPConfig) isReady() bool {
	return c.Host != "" && c.Port != 0 && c.FromAddress != ""
}

type Store struct {
	mu                 sync.Mutex
	path               string
	Projects           map[string]*Project                `json:"projects"`
	Services           map[string]*Service                `json:"services"`
	Deployments        map[string]*Deployment             `json:"deployments"`
	GitHubConfig       *GitHubConfig                      `json:"githubConfig,omitempty"`
	SMTPConfig         *SMTPConfig                        `json:"smtpConfig,omitempty"`
	Users              map[string]*PlatformUser           `json:"users"`
	Sessions           map[string]*Session                `json:"sessions"`
	VerificationTokens map[string]*EmailVerificationToken `json:"verificationTokens"`

	usersByEmail map[string]string // email -> userID, rebuilt after load(), not persisted
}

func NewStore(path string) *Store {
	store := &Store{
		path:               path,
		Projects:           map[string]*Project{},
		Services:           map[string]*Service{},
		Deployments:        map[string]*Deployment{},
		Users:              map[string]*PlatformUser{},
		Sessions:           map[string]*Session{},
		VerificationTokens: map[string]*EmailVerificationToken{},
		usersByEmail:       map[string]string{},
	}
	store.load()
	for _, user := range store.Users {
		store.usersByEmail[user.Email] = user.ID
	}
	return store
}

func (s *Store) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, s)
}

func (s *Store) save() {
	if err := os.MkdirAll(filepath.Dir(s.path), os.ModePerm); err != nil {
		return
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.path, data, 0o644)
}

func newID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// newToken is the same shape as newID but with a larger buffer, since session
// tokens are bearer credentials (not just lookup keys) and warrant more entropy.
func newToken() string {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func (s *Store) CreateProject(name, ownerUserID string) *Project {
	s.mu.Lock()
	defer s.mu.Unlock()

	project := &Project{
		ID:          newID(),
		Name:        name,
		CreatedAt:   time.Now().UTC(),
		OwnerUserID: ownerUserID,
	}
	s.Projects[project.ID] = project
	s.save()
	return project
}

func (s *Store) GetProject(id string) (*Project, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.Projects[id]
	return project, ok
}

func (s *Store) ListProjectsByOwner(userID string) []*Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*Project, 0)
	for _, project := range s.Projects {
		if project.OwnerUserID == userID {
			result = append(result, project)
		}
	}
	return result
}

func (s *Store) SetProjectPocketBase(projectID string, instance *PocketBaseInstance) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if project, ok := s.Projects[projectID]; ok {
		project.PocketBase = instance
		s.save()
	}
}

// DeleteProject removes a project and everything under it (its services and
// their deployments) from the store, returning the removed services so the
// caller can also tear down their live process/listener state (PocketBase
// process, static file server) and on-disk build directories.
func (s *Store) DeleteProject(projectID string) []*Service {
	s.mu.Lock()
	defer s.mu.Unlock()

	var removedServices []*Service
	for serviceID, service := range s.Services {
		if service.ProjectID != projectID {
			continue
		}
		removedServices = append(removedServices, service)
		delete(s.Services, serviceID)
		for deploymentID, deployment := range s.Deployments {
			if deployment.ServiceID == serviceID {
				delete(s.Deployments, deploymentID)
			}
		}
	}

	delete(s.Projects, projectID)
	s.save()
	return removedServices
}

func (s *Store) CreateService(projectID, name, repoURL, branch, rootDirectory, githubAccessToken string) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()

	if branch == "" {
		branch = "main"
	}
	if rootDirectory == "" {
		rootDirectory = "."
	}

	service := &Service{
		ID:                newID(),
		ProjectID:         projectID,
		Name:              name,
		RepoURL:           repoURL,
		Branch:            branch,
		RootDirectory:     rootDirectory,
		CreatedAt:         time.Now().UTC(),
		GitHubAccessToken: githubAccessToken,
	}
	s.Services[service.ID] = service
	s.save()
	return service
}

func (s *Store) GetService(id string) (*Service, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	service, ok := s.Services[id]
	return service, ok
}

// ListServicesByProject returns every service belonging to a project, e.g. to
// show the dashboard which running instance (if any) is currently serving it.
func (s *Store) ListServicesByProject(projectID string) []*Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*Service, 0)
	for _, service := range s.Services {
		if service.ProjectID == projectID {
			result = append(result, service)
		}
	}
	return result
}

// ListServicesWithAutoDeploy returns every service that has a GitHub token on
// file, i.e. was created through the OAuth repo picker rather than a manual
// repo URL - these are the only ones the auto-deploy poller can check.
func (s *Store) ListServicesWithAutoDeploy() []*Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []*Service
	for _, service := range s.Services {
		if service.GitHubAccessToken != "" {
			result = append(result, service)
		}
	}
	return result
}

// SetServiceLastSeenCommit records the commit SHA that's now deployed (or
// being deployed) for a service, so the auto-deploy poller doesn't re-trigger
// on the same commit. Returns false if it was already at that SHA (i.e. the
// caller lost a race with another trigger for the same commit).
func (s *Store) SetServiceLastSeenCommit(serviceID, sha string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	service, ok := s.Services[serviceID]
	if !ok || service.LastSeenCommitSHA == sha {
		return false
	}
	service.LastSeenCommitSHA = sha
	s.save()
	return true
}

func (s *Store) SetServiceRuntime(serviceID string, port int, publicURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if service, ok := s.Services[serviceID]; ok {
		service.Port = port
		service.PublicURL = publicURL
		s.save()
	}
}

func (s *Store) SetServiceHooks(serviceID string, count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if service, ok := s.Services[serviceID]; ok {
		service.HooksActive = count > 0
		service.HooksCount = count
		s.save()
	}
}

// CreateDeployment creates a new deployment for a service, unless one is
// already queued or running - in which case it returns that existing
// deployment instead (created=false). Without this check-and-create being
// atomic under one lock, a manual "Trigger Deploy" click racing the
// auto-deploy poller (or two overlapping triggers of any kind) could each
// pass a separate "is one already running?" check before either had created
// its deployment, resulting in two deployments for the same commit.
func (s *Store) CreateDeployment(serviceID string) (deployment *Deployment, created bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.Deployments {
		if existing.ServiceID == serviceID && (existing.Status == "queued" || existing.Status == "running") {
			return existing, false
		}
	}

	deployment = &Deployment{
		ID:        newID(),
		ServiceID: serviceID,
		Status:    "queued",
		CreatedAt: time.Now().UTC(),
	}
	s.Deployments[deployment.ID] = deployment
	s.pruneDeploymentsForService(serviceID)
	s.save()
	return deployment, true
}

// pruneDeploymentsForService keeps only the most recent
// maxDeploymentsPerService deployments for a service, deleting older ones.
// Callers must hold s.mu.
func (s *Store) pruneDeploymentsForService(serviceID string) {
	var forService []*Deployment
	for _, deployment := range s.Deployments {
		if deployment.ServiceID == serviceID {
			forService = append(forService, deployment)
		}
	}
	if len(forService) <= maxDeploymentsPerService {
		return
	}

	sort.Slice(forService, func(i, j int) bool {
		return forService[i].CreatedAt.After(forService[j].CreatedAt)
	})
	toRemove := forService[maxDeploymentsPerService:]
	for _, deployment := range toRemove {
		delete(s.Deployments, deployment.ID)
	}

	// A reverted deployment reuses an earlier deployment's BuildDir rather
	// than copying it, so only delete a BuildDir from disk once nothing
	// still references it.
	for _, deployment := range toRemove {
		if deployment.BuildDir == "" {
			continue
		}
		stillReferenced := false
		for _, remaining := range s.Deployments {
			if remaining.BuildDir == deployment.BuildDir {
				stillReferenced = true
				break
			}
		}
		if !stillReferenced {
			_ = os.RemoveAll(deployment.BuildDir)
		}
	}
}

func (s *Store) GetDeployment(id string) (*Deployment, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	deployment, ok := s.Deployments[id]
	return deployment, ok
}

// ListDeploymentsByService returns a service's deployments, newest first.
func (s *Store) ListDeploymentsByService(serviceID string) []*Deployment {
	s.mu.Lock()
	defer s.mu.Unlock()

	var result []*Deployment
	for _, deployment := range s.Deployments {
		if deployment.ServiceID == serviceID {
			result = append(result, deployment)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

func (s *Store) SetDeploymentCommit(id, sha, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deployment, ok := s.Deployments[id]; ok {
		deployment.CommitSHA = sha
		deployment.CommitMessage = message
		s.save()
	}
}

func (s *Store) SetDeploymentBuildDir(id, buildDir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deployment, ok := s.Deployments[id]; ok {
		deployment.BuildDir = buildDir
		s.save()
	}
}

// CreateRevertDeployment records a new deployment entry that reuses an
// existing build (identified by sourceBuildDir) instead of building one,
// so a revert shows up in the service's deployment history like any other
// deploy and participates in the same retention pruning.
func (s *Store) CreateRevertDeployment(serviceID, sourceBuildDir, commitSHA, commitMessage string) *Deployment {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	deployment := &Deployment{
		ID:            newID(),
		ServiceID:     serviceID,
		Status:        "success",
		CreatedAt:     now,
		FinishedAt:    &now,
		BuildDir:      sourceBuildDir,
		CommitSHA:     commitSHA,
		CommitMessage: commitMessage,
	}
	s.Deployments[deployment.ID] = deployment
	s.pruneDeploymentsForService(serviceID)
	s.save()
	return deployment
}

func (s *Store) GetGitHubConfig() GitHubConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.GitHubConfig != nil {
		return *s.GitHubConfig
	}
	return GitHubConfig{}
}

func (s *Store) SetGitHubConfig(clientID, clientSecret string) GitHubConfig {
	s.mu.Lock()
	defer s.mu.Unlock()

	current := GitHubConfig{}
	if s.GitHubConfig != nil {
		current = *s.GitHubConfig
	}

	current.OAuthClientID = clientID
	if clientSecret != "" {
		current.OAuthClientSecret = clientSecret
	}

	s.GitHubConfig = &current
	s.save()
	return current
}

func (s *Store) GetSMTPConfig() SMTPConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SMTPConfig != nil {
		return *s.SMTPConfig
	}
	return SMTPConfig{}
}

func (s *Store) SetSMTPConfig(config SMTPConfig) SMTPConfig {
	s.mu.Lock()
	defer s.mu.Unlock()

	current := SMTPConfig{}
	if s.SMTPConfig != nil {
		current = *s.SMTPConfig
	}

	current.Host = config.Host
	current.Port = config.Port
	current.Username = config.Username
	current.FromAddress = config.FromAddress
	if config.Password != "" {
		current.Password = config.Password
	}

	s.SMTPConfig = &current
	s.save()
	return current
}

func (s *Store) CreateUser(email, passwordHash string) (*PlatformUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, taken := s.usersByEmail[email]; taken {
		return nil, fmt.Errorf("an account with this email already exists")
	}

	user := &PlatformUser{
		ID:           newID(),
		Email:        email,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now().UTC(),
	}
	s.Users[user.ID] = user
	s.usersByEmail[email] = user.ID
	s.save()
	return user, nil
}

func (s *Store) GetUserByEmail(email string) (*PlatformUser, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.usersByEmail[email]
	if !ok {
		return nil, false
	}
	user, ok := s.Users[id]
	return user, ok
}

func (s *Store) GetUser(id string) (*PlatformUser, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.Users[id]
	return user, ok
}

const verificationTokenTTL = 24 * time.Hour

func (s *Store) CreateVerificationToken(userID string) *EmailVerificationToken {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	token := &EmailVerificationToken{
		Token:     newToken(),
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(verificationTokenTTL),
	}
	s.VerificationTokens[token.Token] = token
	s.save()
	return token
}

// ConsumeVerificationToken validates and deletes the token (single-use),
// then marks the corresponding user's email as verified.
func (s *Store) ConsumeVerificationToken(token string) (*PlatformUser, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	verification, ok := s.VerificationTokens[token]
	if !ok || time.Now().UTC().After(verification.ExpiresAt) {
		return nil, false
	}
	delete(s.VerificationTokens, token)

	user, ok := s.Users[verification.UserID]
	if !ok {
		return nil, false
	}
	user.EmailVerified = true
	s.save()
	return user, true
}

const sessionTTL = 30 * 24 * time.Hour

func (s *Store) CreateSession(userID string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	session := &Session{
		Token:     newToken(),
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(sessionTTL),
	}
	s.Sessions[session.Token] = session
	s.save()
	return session
}

// GetSession treats an expired session as not-found (lazy expiry - no
// background sweep needed given the low session volume here).
func (s *Store) GetSession(token string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.Sessions[token]
	if !ok || time.Now().UTC().After(session.ExpiresAt) {
		return nil, false
	}
	return session, true
}

func (s *Store) DeleteSession(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.Sessions[token]; ok {
		delete(s.Sessions, token)
		s.save()
	}
}

func (s *Store) UpdateDeploymentStatus(id, status, errMessage string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	deployment, ok := s.Deployments[id]
	if !ok {
		return
	}

	deployment.Status = status
	deployment.Error = errMessage

	if status == "success" || status == "failed" {
		now := time.Now().UTC()
		deployment.FinishedAt = &now
	}

	s.save()
}
