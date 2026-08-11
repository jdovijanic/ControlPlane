package main

import (
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// requireAuth wraps a handler so it only runs once the caller's bearer token
// resolves to a live session and user - mirrors the plain http.HandlerFunc
// style used everywhere else in this codebase (no framework/middleware chain).
func (s *server) requireAuth(next func(w http.ResponseWriter, r *http.Request, user *PlatformUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}

		session, ok := s.store.GetSession(token)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid or expired session")
			return
		}

		user, ok := s.store.GetUser(session.UserID)
		if !ok {
			writeError(w, http.StatusUnauthorized, "user not found")
			return
		}

		next(w, r, user)
	}
}

// requireProjectOwner returns (project, true) only if the project exists and
// is owned by user. It returns false (not a distinct "forbidden" state) on
// mismatch, so handlers naturally respond 404 - same as an unknown ID -
// rather than leaking whether a project exists to non-owners.
func (s *server) requireProjectOwner(user *PlatformUser, projectID string) (*Project, bool) {
	project, ok := s.store.GetProject(projectID)
	if !ok || project.OwnerUserID != user.ID {
		return nil, false
	}
	return project, true
}

func sanitizeUser(user *PlatformUser) map[string]any {
	return map[string]any{
		"id":            user.ID,
		"email":         user.Email,
		"createdAt":     user.CreatedAt,
		"emailVerified": user.EmailVerified,
	}
}

// sendVerificationEmail creates a fresh token and emails (or logs, if SMTP
// isn't configured yet) the verification link for the given user.
func (s *server) sendVerificationEmail(user *PlatformUser) error {
	token := s.store.CreateVerificationToken(user.ID)
	uiURL := getEnv("CONTROL_PLANE_UI_URL", "http://localhost:5173")
	link := uiURL + "/verify-email?token=" + token.Token

	body := "Welcome to ControlPlane! Confirm your email by opening this link:\n\n" + link +
		"\n\nThis link expires in 24 hours."
	return sendEmail(s.store.GetSMTPConfig(), user.Email, "Verify your ControlPlane account", body)
}

func (s *server) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(body.Email))
	if !emailPattern.MatchString(email) {
		writeError(w, http.StatusBadRequest, "a valid email is required")
		return
	}
	if len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	passwordHash, err := hashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	user, err := s.store.CreateUser(email, passwordHash)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	if err := s.sendVerificationEmail(user); err != nil {
		writeError(w, http.StatusInternalServerError, "account created but sending the verification email failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "Check your email to verify your account before logging in.",
	})
}

func (s *server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(body.Email))
	user, ok := s.store.GetUserByEmail(email)
	if !ok || !checkPassword(user.PasswordHash, body.Password) {
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	if !user.EmailVerified {
		writeError(w, http.StatusForbidden, "Please verify your email before logging in - check your inbox!")
		return
	}

	session := s.store.CreateSession(user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"token": session.Token, "user": sanitizeUser(user)})
}

func (s *server) handleAuthLogout(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	s.store.DeleteSession(bearerToken(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleAuthMe(w http.ResponseWriter, r *http.Request, user *PlatformUser) {
	writeJSON(w, http.StatusOK, sanitizeUser(user))
}

func (s *server) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	user, ok := s.store.ConsumeVerificationToken(body.Token)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid or expired verification link")
		return
	}

	// Verifying logs the user in directly, so they don't have to re-enter
	// their password right after clicking the email link.
	session := s.store.CreateSession(user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"token": session.Token, "user": sanitizeUser(user)})
}

func (s *server) handleAuthResendVerification(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(body.Email))
	user, ok := s.store.GetUserByEmail(email)
	// Deliberately vague response either way, so this endpoint can't be used
	// to enumerate which emails have an account.
	const genericMessage = "If an account with this email exists and isn't verified yet, a new verification email has been sent."
	if ok && !user.EmailVerified {
		if err := s.sendVerificationEmail(user); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to send verification email: "+err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": genericMessage})
}

func (s *server) handleGetPlatformSMTPConfig(w http.ResponseWriter, r *http.Request) {
	config := s.store.GetSMTPConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"host":        config.Host,
		"port":        config.Port,
		"username":    config.Username,
		"fromAddress": config.FromAddress,
		"hasPassword": config.Password != "",
		"isSMTPReady": config.isReady(),
	})
}

func (s *server) handlePutPlatformSMTPConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Host        string `json:"host"`
		Port        int    `json:"port"`
		Username    string `json:"username"`
		Password    string `json:"password"`
		FromAddress string `json:"fromAddress"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	if strings.TrimSpace(body.Host) == "" || strings.TrimSpace(body.FromAddress) == "" {
		writeError(w, http.StatusBadRequest, "host and fromAddress are required")
		return
	}

	config := s.store.SetSMTPConfig(SMTPConfig{
		Host:        strings.TrimSpace(body.Host),
		Port:        body.Port,
		Username:    strings.TrimSpace(body.Username),
		Password:    body.Password,
		FromAddress: strings.TrimSpace(body.FromAddress),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"host":        config.Host,
		"port":        config.Port,
		"username":    config.Username,
		"fromAddress": config.FromAddress,
		"hasPassword": config.Password != "",
		"isSMTPReady": config.isReady(),
	})
}
