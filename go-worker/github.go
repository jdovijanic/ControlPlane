package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// effectiveGitHubConfig merges the admin-configured runtime values with
// environment variable fallbacks, so the platform owner can set things up
// either via the admin UI or via deployment env vars.
func effectiveGitHubConfig(store *Store) GitHubConfig {
	config := store.GetGitHubConfig()

	if config.OAuthClientID == "" {
		config.OAuthClientID = strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_ID"))
	}
	if config.OAuthClientSecret == "" {
		config.OAuthClientSecret = strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"))
	}

	return config
}

func writeGitHubConfigResponse(w http.ResponseWriter, config GitHubConfig) {
	writeJSON(w, http.StatusOK, map[string]any{
		"oauthClientId":        config.OAuthClientID,
		"hasOAuthClientSecret": config.OAuthClientSecret != "",
		"isOAuthReady":         config.OAuthClientID != "" && config.OAuthClientSecret != "",
	})
}

func (s *server) handleGetPlatformGithubConfig(w http.ResponseWriter, r *http.Request) {
	writeGitHubConfigResponse(w, effectiveGitHubConfig(s.store))
}

func (s *server) handlePutPlatformGithubConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OAuthClientID     string `json:"oauthClientId"`
		OAuthClientSecret string `json:"oauthClientSecret"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	if strings.TrimSpace(body.OAuthClientID) == "" {
		writeError(w, http.StatusBadRequest, "oauthClientId is required")
		return
	}

	s.store.SetGitHubConfig(strings.TrimSpace(body.OAuthClientID), strings.TrimSpace(body.OAuthClientSecret))
	writeGitHubConfigResponse(w, effectiveGitHubConfig(s.store))
}

func (s *server) handleGithubOAuthURL(w http.ResponseWriter, r *http.Request) {
	config := effectiveGitHubConfig(s.store)
	if config.OAuthClientID == "" {
		writeError(w, http.StatusServiceUnavailable, "GitHub authorization is currently unavailable. Platform administrator must configure GitHub OAuth Client ID/Secret.")
		return
	}

	query := r.URL.Query()
	values := url.Values{}
	values.Set("client_id", config.OAuthClientID)
	values.Set("scope", "repo")
	if redirectURI := query.Get("redirectUri"); redirectURI != "" {
		values.Set("redirect_uri", redirectURI)
	}
	if state := query.Get("state"); state != "" {
		values.Set("state", state)
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"url": "https://github.com/login/oauth/authorize?" + values.Encode(),
	})
}

func (s *server) handleGithubOAuthExchange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code        string `json:"code"`
		RedirectURI string `json:"redirectUri"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	if strings.TrimSpace(body.Code) == "" {
		writeError(w, http.StatusBadRequest, "code is required")
		return
	}

	config := effectiveGitHubConfig(s.store)
	if config.OAuthClientID == "" || config.OAuthClientSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "GitHub authorization is currently unavailable. Platform administrator must configure GitHub OAuth Client ID/Secret.")
		return
	}

	form := url.Values{}
	form.Set("client_id", config.OAuthClientID)
	form.Set("client_secret", config.OAuthClientSecret)
	form.Set("code", body.Code)
	if body.RedirectURI != "" {
		form.Set("redirect_uri", body.RedirectURI)
	}

	request, err := http.NewRequest(http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	client := &http.Client{}
	response, err := client.Do(request)
	if err != nil {
		writeError(w, http.StatusBadGateway, "GitHub token exchange failed: "+err.Error())
		return
	}
	defer response.Body.Close()

	var payload struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadGateway, "invalid response from GitHub: "+err.Error())
		return
	}

	if payload.AccessToken == "" {
		message := payload.ErrorDescription
		if message == "" {
			message = payload.Error
		}
		if message == "" {
			message = "GitHub did not return an access token"
		}
		writeError(w, http.StatusBadGateway, message)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"accessToken": payload.AccessToken})
}

type githubRepository struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	CloneURL      string `json:"clone_url"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
}

func (s *server) handleGithubRepositories(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing access token")
		return
	}

	request, err := http.NewRequest(http.MethodGet, "https://api.github.com/user/repos?per_page=100&sort=updated&affiliation=owner,collaborator", nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "ControlPlane")

	client := &http.Client{}
	response, err := client.Do(request)
	if err != nil {
		writeError(w, http.StatusBadGateway, "GitHub request failed: "+err.Error())
		return
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		writeError(w, http.StatusBadGateway, "GitHub returned "+response.Status+": "+string(body))
		return
	}

	var repositories []githubRepository
	if err := json.NewDecoder(response.Body).Decode(&repositories); err != nil {
		writeError(w, http.StatusBadGateway, "invalid response from GitHub: "+err.Error())
		return
	}

	result := make([]map[string]any, 0, len(repositories))
	for _, repo := range repositories {
		defaultBranch := repo.DefaultBranch
		if defaultBranch == "" {
			defaultBranch = "main"
		}
		result = append(result, map[string]any{
			"id":            repo.ID,
			"name":          repo.Name,
			"fullName":      repo.FullName,
			"owner":         repo.Owner.Login,
			"cloneUrl":      repo.CloneURL,
			"htmlUrl":       repo.HTMLURL,
			"defaultBranch": defaultBranch,
			"private":       repo.Private,
		})
	}

	writeJSON(w, http.StatusOK, result)
}

func bearerToken(r *http.Request) string {
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	return strings.TrimSpace(r.Header.Get("X-Access-Token"))
}
