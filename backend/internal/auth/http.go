package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"time"
)

const cookieName = "__Host-xom-session"

func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/session", s.getSession)
	mux.Handle("POST /api/auth/setup", protect(s.postSetup))
	mux.Handle("POST /api/auth/login", protect(s.postLogin))
	mux.Handle("POST /api/auth/logout", protect(s.postLogout))
	mux.HandleFunc("GET /api/system/audit", s.getAudit)
}

func protect(next http.HandlerFunc) http.Handler {
	origin := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site := r.Header.Get("Sec-Fetch-Site")
		if r.Header.Get("X-Xom-Request") != "1" || (site != "" && site != "same-origin") || origin.Check(r) != nil {
			reply(w, http.StatusForbidden, map[string]string{"code": "csrf_rejected"})
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			reply(w, http.StatusUnsupportedMediaType, map[string]string{"code": "expected_json"})
			return
		}
		next(w, r)
	})
}

// Protect applies the same origin and request checks to authenticated JSON writes.
func Protect(next http.HandlerFunc) http.Handler { return protect(next) }

func (s *Service) RequireOwner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.OwnerAuthorized(w, r) {
			next(w, r)
		}
	}
}

func (s *Service) OwnerAuthorized(w http.ResponseWriter, r *http.Request) bool {
	authorized, err := s.OwnerSessionActive(r)
	if err != nil {
		replyFailure(w, err)
		return false
	}
	if !authorized {
		reply(w, http.StatusUnauthorized, map[string]string{"code": "owner_required"})
		return false
	}
	return true
}

func (s *Service) OwnerSessionActive(r *http.Request) (bool, error) {
	state, err := s.state(r.Context(), requestToken(r))
	return state.Owner != nil, err
}

func readJSON(w http.ResponseWriter, r *http.Request, payload any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(payload) != nil || decoder.Decode(new(any)) != io.EOF {
		replyFailure(w, errInvalid)
		return false
	}
	return true
}

func (s *Service) getSession(w http.ResponseWriter, r *http.Request) {
	state, err := s.state(r.Context(), requestToken(r))
	if err != nil {
		replyFailure(w, err)
		return
	}
	reply(w, http.StatusOK, state)
}

func (s *Service) postSetup(w http.ResponseWriter, r *http.Request) {
	var input setupInput
	if !readJSON(w, r, &input) || !s.acquire(w) {
		return
	}
	defer func() { <-s.slot }()
	result, err := s.setup(r.Context(), input)
	replySession(w, result, err)
}

func (s *Service) postLogin(w http.ResponseWriter, r *http.Request) {
	var input loginInput
	if !readJSON(w, r, &input) || !s.acquire(w) {
		return
	}
	defer func() { <-s.slot }()
	result, err := s.login(r.Context(), input)
	replySession(w, result, err)
}

func (s *Service) acquire(w http.ResponseWriter) bool {
	select {
	case s.slot <- struct{}{}:
		return true
	default:
		replyFailure(w, errThrottled)
		return false
	}
}

func (s *Service) postLogout(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !readJSON(w, r, &input) {
		return
	}
	if err := s.logout(r.Context(), requestToken(r)); err != nil {
		replyFailure(w, err)
		return
	}
	writeCookie(w, "", time.Unix(0, 0), -1)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) getAudit(w http.ResponseWriter, r *http.Request) {
	if !s.OwnerAuthorized(w, r) {
		return
	}
	events, err := s.events(r.Context())
	if err != nil {
		replyFailure(w, err)
		return
	}
	reply(w, http.StatusOK, events)
}

func requestToken(r *http.Request) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil || len(cookie.Value) != 43 {
		return ""
	}
	return cookie.Value
}

func replySession(w http.ResponseWriter, result session, err error) {
	if err != nil {
		replyFailure(w, err)
		return
	}
	writeCookie(w, result.token, time.Unix(result.state.ExpiresAt, 0), int(sessionLifetime/time.Second))
	reply(w, http.StatusOK, result.state)
}

func writeCookie(w http.ResponseWriter, token string, expiry time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Expires: expiry, MaxAge: maxAge, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func replyFailure(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "unavailable"
	switch {
	case errors.Is(err, errInvalid):
		status, code = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, errConfigured):
		status, code = http.StatusConflict, "already_configured"
	case errors.Is(err, errUnconfigured):
		status, code = http.StatusConflict, "setup_required"
	case errors.Is(err, errSetupCode):
		status, code = http.StatusForbidden, "invalid_setup_code"
	case errors.Is(err, errCredentials):
		status, code = http.StatusUnauthorized, "invalid_credentials"
	case errors.Is(err, errThrottled):
		status, code = http.StatusTooManyRequests, "try_later"
		w.Header().Set("Retry-After", strconv.Itoa(int(loginCooldown/time.Second)))
	default:
		log.Printf("owner endpoint failed")
	}
	reply(w, status, map[string]string{"code": code})
}

func reply(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
