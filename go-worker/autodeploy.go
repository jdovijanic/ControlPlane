package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// autoDeployPollInterval balances responsiveness against GitHub's API rate
// limit: each tick is one authenticated request per service (5000/hour cap
// per user's own token), so this comfortably supports a dozen or so services
// per user checked in parallel.
const autoDeployPollInterval = 10 * time.Second

// autoDeployMaxConcurrentChecks caps how many GitHub API checks run at once
// per tick. With many users on one ControlPlane instance, the total number
// of auto-deploy-enabled services can be large even though any one user only
// has a couple - checking them sequentially would make each tick take longer
// than the poll interval itself as that total grows. Bounding concurrency
// keeps tick duration roughly constant regardless of user count.
const autoDeployMaxConcurrentChecks = 20

var githubRepoURLPattern = regexp.MustCompile(`github\.com[/:]([^/]+)/([^/.]+)(?:\.git)?/?$`)

// startAutoDeployPoller periodically checks every service created via the
// GitHub OAuth repo picker (i.e. one with a stored access token) for new
// commits on its branch, triggering a redeploy the same way a manual
// "Trigger Deploy" click would. Services added via a manual repo URL have no
// token and are skipped - see ListServicesWithAutoDeploy.
func startAutoDeployPoller(store *Store, pocketBase *pocketBaseManager, staticServers *staticServerManager, runtimeRoot string) {
	go func() {
		ticker := time.NewTicker(autoDeployPollInterval)
		defer ticker.Stop()
		for range ticker.C {
			checkServicesForNewCommits(store, pocketBase, staticServers, runtimeRoot)
		}
	}()
}

func checkServicesForNewCommits(store *Store, pocketBase *pocketBaseManager, staticServers *staticServerManager, runtimeRoot string) {
	services := store.ListServicesWithAutoDeploy()

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, autoDeployMaxConcurrentChecks)

	for _, service := range services {
		wg.Add(1)
		semaphore <- struct{}{}
		go func(service *Service) {
			defer wg.Done()
			defer func() { <-semaphore }()
			checkServiceForNewCommit(store, pocketBase, staticServers, runtimeRoot, service)
		}(service)
	}

	wg.Wait()
}

func checkServiceForNewCommit(store *Store, pocketBase *pocketBaseManager, staticServers *staticServerManager, runtimeRoot string, service *Service) {
	sha, err := latestCommitSHA(service.RepoURL, service.Branch, service.GitHubAccessToken)
	if err != nil {
		log.Printf("auto-deploy: checking %s failed: %v", service.Name, err)
		return
	}
	if sha == "" || sha == service.LastSeenCommitSHA {
		return
	}
	// Claim this commit before triggering, so an overlapping tick (a slow
	// deploy still running past the next poll) can't double-trigger.
	if !store.SetServiceLastSeenCommit(service.ID, sha) {
		return
	}

	project, ok := store.GetProject(service.ProjectID)
	if !ok {
		log.Printf("auto-deploy: project for service %s not found", service.Name)
		return
	}

	log.Printf("auto-deploy: new commit %s on %s, redeploying %s", sha[:min(7, len(sha))], service.Branch, service.Name)
	triggerDeployment(store, pocketBase, staticServers, runtimeRoot, service, project)
}

// latestCommitSHA asks GitHub's API for a branch's current head commit,
// rather than shelling out to git, since we need this on every poll tick for
// every auto-deploy-enabled service without touching disk.
func latestCommitSHA(repoURL, branch, accessToken string) (string, error) {
	owner, repo, ok := parseGitHubRepo(repoURL)
	if !ok {
		return "", fmt.Errorf("not a github.com repo URL: %s", repoURL)
	}

	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/branches/%s", owner, repo, branch)
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ControlPlane")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github api returned %d for %s/%s@%s", resp.StatusCode, owner, repo, branch)
	}

	var payload struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	return payload.Commit.SHA, nil
}

func parseGitHubRepo(repoURL string) (owner, repo string, ok bool) {
	matches := githubRepoURLPattern.FindStringSubmatch(repoURL)
	if len(matches) != 3 {
		return "", "", false
	}
	return matches[1], matches[2], true
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
