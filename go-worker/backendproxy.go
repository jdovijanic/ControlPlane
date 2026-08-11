package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// handleBackendProxy exposes a project's entire PocketBase REST API (records,
// collections, auth, files - everything) through one generic authenticated
// route, instead of hand-rolling a wrapper for each PocketBase endpoint. The
// caller only ever holds a ControlPlane platform token; PocketBase's own
// superuser token is injected here and never seen by the caller.
func (s *server) handleBackendProxy(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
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

	token, err := s.pocketBase.SuperuserToken(instance, project.ID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "pocketbase auth failed: "+err.Error())
		return
	}

	target, err := url.Parse(instance.URL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "invalid pocketbase url")
		return
	}

	rest := r.PathValue("rest")

	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = "/" + strings.TrimPrefix(rest, "/")
		req.Header.Set("Authorization", token)
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("pocketbase request failed: %v", err))
	}

	proxy.ServeHTTP(w, r)
}
