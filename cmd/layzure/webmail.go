package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/HanzCEO/layzure/internal/mailbox"
	"github.com/HanzCEO/layzure/internal/plugin"
	"github.com/HanzCEO/layzure/internal/setup"
)

const (
	sessionCookie = "__Host-layzure_session"
	sessionLife   = 12 * time.Hour
	loginWindow   = time.Minute
)

type webmailSessionKey struct{}

type webmailSession struct {
	address  string
	password string
	expires  time.Time
}

type loginAttempts struct {
	count   int
	expires time.Time
}

type webmailSessions struct {
	mu       sync.Mutex
	sessions map[string]webmailSession
	attempts map[netip.Addr]loginAttempts
}

func newWebmailSessions() *webmailSessions {
	return &webmailSessions{
		sessions: make(map[string]webmailSession),
		attempts: make(map[netip.Addr]loginAttempts),
	}
}

func (s *webmailSessions) find(r *http.Request) (webmailSession, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return webmailSession{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[cookie.Value]
	if ok && time.Now().Before(session.expires) {
		return session, true
	}
	delete(s.sessions, cookie.Value)
	return webmailSession{}, false
}

func (s *webmailSessions) remove(r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.sessions, cookie.Value)
	}
}

func (s *webmailSessions) create(address, password string) (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, entry := range s.sessions {
		if !now.Before(entry.expires) {
			delete(s.sessions, key)
		}
	}
	if len(s.sessions) >= 64 {
		return "", errors.New("Too many active webmail sessions. Sign out on another device or try again later.")
	}
	s.sessions[token] = webmailSession{address: address, password: password, expires: now.Add(sessionLife)}
	return token, nil
}

func (s *webmailSessions) allowLogin(r *http.Request) bool {
	// The private proxy listener is reached through a proxy which replaces X-Real-IP.
	host := r.Header.Get("X-Real-IP")
	if r.TLS != nil || host == "" {
		host, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	address = address.Unmap()
	if address.Is6() {
		address = netip.PrefixFrom(address, 64).Masked().Addr()
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, entry := range s.attempts {
		if !now.Before(entry.expires) {
			delete(s.attempts, key)
		}
	}
	attempt := s.attempts[address]
	if attempt.count >= 6 || (attempt.count == 0 && len(s.attempts) >= 256) {
		return false
	}
	if attempt.count == 0 {
		attempt.expires = now.Add(loginWindow)
	}
	attempt.count++
	s.attempts[address] = attempt
	return true
}

func setWebmailCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func requestPassword(ctx context.Context, localPassword string) string {
	if session, ok := ctx.Value(webmailSessionKey{}).(webmailSession); ok {
		return session.password
	}
	return localPassword
}

func (s webmailSession) canManageDomains(manager *setup.Manager) bool {
	_, owner, ok := manager.MailAccount("")
	return ok && owner != "" && s.address == owner
}

// webmailAdmin guards domain and mailbox management for signed-in mailboxes.
// Reading domains is open to any session so a domain admin can see its own
// domain. Changing domains stays with the owner. Adding mailboxes is open to
// any session because CreateMailbox enforces the per-domain admin.
func webmailAdmin(sessions *webmailSessions, manager *setup.Manager) http.Handler {
	admin := http.NewServeMux()
	registerDomains(admin, manager)
	registerMailboxAdmin(admin, manager)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := sessions.find(r)
		if !ok {
			respond(w, http.StatusUnauthorized, map[string]string{"error": "Sign in to manage domains and mailboxes."})
			return
		}
		if r.Method != http.MethodGet && r.URL.Path != "/api/mailboxes" && !session.canManageDomains(manager) {
			respond(w, http.StatusForbidden, map[string]string{"error": "Sign in with the original mailbox to manage domains."})
			return
		}
		ctx := context.WithValue(r.Context(), webmailSessionKey{}, session)
		admin.ServeHTTP(w, r.WithContext(ctx))
	})
}

func webmailHandler(host func() string, manager *setup.Manager, files http.Handler, plugins *plugin.Store) http.Handler {
	sessions := newWebmailSessions()
	mail := http.NewServeMux()
	registerMailbox(mail, manager)
	registerIntegrations(mail, manager, false)

	pluginRoutes := http.NewServeMux()
	registerPluginUse(pluginRoutes, manager, plugins)
	registerAgentSettings(pluginRoutes, manager)
	pluginRoutes.Handle("/api/", plugins.Middleware(mail, func(r *http.Request) plugin.HostContext {
		return pluginHost(r.Context(), manager, "")
	}))
	mux := http.NewServeMux()
	admin := webmailAdmin(sessions, manager)
	mux.Handle("/api/domains", admin)
	mux.Handle("/api/domains/", admin)
	mux.Handle("/api/mailboxes", admin)
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := sessions.find(r)
		if !ok {
			respond(w, http.StatusUnauthorized, map[string]string{"error": "Sign in to open webmail."})
			return
		}
		ctx := context.WithValue(r.Context(), webmailSessionKey{}, session)
		pluginRoutes.ServeHTTP(w, r.WithContext(ctx))
	}))
	mux.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		if !manager.SetupComplete() {
			respond(w, http.StatusServiceUnavailable, map[string]string{"error": "Webmail will be available after private setup is complete."})
			return
		}
		session, signedIn := sessions.find(r)
		view := struct {
			setup.State
			Webmail          bool     `json:"webmail"`
			SignedIn         bool     `json:"signedIn"`
			CanManageDomains bool     `json:"canManageDomains"`
			AdminDomains     []string `json:"adminDomains"`
		}{
			State:   setup.State{Step: 4, Host: host(), MailOnline: true},
			Webmail: true, SignedIn: signedIn, AdminDomains: []string{},
		}
		if signedIn {
			state := manager.Status()
			view.Host, view.Address = state.Host, session.address
			view.MailOnline, view.CertExpiry = state.MailOnline, state.CertExpiry
			view.AdminDomains = manager.AdminDomains(session.address)
			if session.canManageDomains(manager) {
				view.CanManageDomains = true
				view.Mode, view.IP = state.Mode, state.IP
			}
		}
		respond(w, http.StatusOK, view)
	})
	mux.HandleFunc("POST /api/session/login", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Address, Password string }
		if !readJSON(w, r, &input) {
			return
		}
		if !sessions.allowLogin(r) {
			w.Header().Set("Retry-After", "60")
			respond(w, http.StatusTooManyRequests, map[string]string{"error": "Too many sign-in attempts. Try again in a minute."})
			return
		}
		state := manager.Status()
		if state.Step != 4 || !state.MailOnline {
			respond(w, http.StatusServiceUnavailable, map[string]string{"error": "The mailbox is temporarily unavailable."})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		host, address, found := manager.MailAccount(input.Address)
		if !found || strings.TrimSpace(input.Address) == "" || mailbox.Authenticate(ctx, host, address, input.Password) != nil {
			respond(w, http.StatusUnauthorized, map[string]string{"error": "Check your email address and mailbox password."})
			return
		}
		sessions.remove(r)
		token, err := sessions.create(address, input.Password)
		if err != nil {
			respond(w, http.StatusServiceUnavailable, map[string]string{"error": "Could not open a webmail session. Try again later."})
			return
		}
		setWebmailCookie(w, token, int(sessionLife.Seconds()))
		respond(w, http.StatusOK, map[string]string{"address": address})
	})
	mux.HandleFunc("POST /api/session/logout", func(w http.ResponseWriter, r *http.Request) {
		if !readJSON(w, r, &struct{}{}) {
			return
		}
		sessions.remove(r)
		setWebmailCookie(w, "", -1)
		respond(w, http.StatusOK, struct{}{})
	})
	mux.Handle("/", files)
	return webmailOrigin(host, mux)
}

func webmailOrigin(configuredHost func() string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := configuredHost()
		if host == "" || !strings.EqualFold(r.Host, host) || (r.TLS == nil && r.Header.Get("X-Forwarded-Proto") != "https") {
			http.Error(w, "Open webmail using its HTTPS address.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != "https://"+host {
			http.Error(w, "Use the webmail page to make changes.", http.StatusForbidden)
			return
		}
		browserHeaders(w)
		next.ServeHTTP(w, r)
	})
}

func challengeAndRedirect(challenge http.Handler, configuredHost func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/.well-known/acme-challenge/") {
			challenge.ServeHTTP(w, r)
			return
		}
		host := configuredHost()
		if host == "" || !strings.EqualFold(r.Host, host) || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}
