package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HanzCEO/layzure/internal/plugin"
	"github.com/HanzCEO/layzure/internal/setup"
)

func TestPublicWebmailRejectsUnprotectedRequests(t *testing.T) {
	const host = "mail.example.test"
	plugins, err := plugin.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := webmailHandler(func() string { return host }, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), plugins)
	tests := []struct {
		name, method, path, host, proto, origin string
		status                                  int
	}{
		{"public page", "GET", "/", host, "https", "", 200},
		{"wrong host", "GET", "/", "other.example.test", "https", "", 403},
		{"cleartext", "GET", "/", host, "http", "", 403},
		{"cross origin", "POST", "/api/session/login", host, "https", "https://other.example.test", 403},
		{"missing origin", "POST", "/api/inbox", host, "https", "", 403},
		{"no session", "POST", "/api/inbox", host, "https", "https://" + host, 401},
		{"read agent settings without a session", "GET", "/api/assistant/settings", host, "https", "", 401},
		{"save agent settings without a session", "POST", "/api/assistant/settings", host, "https", "https://" + host, 401},
		{"domains require a session", "GET", "/api/domains", host, "https", "", 401},
		{"domain changes require same origin", "POST", "/api/domains/start", host, "https", "https://other.example.test", 403},
		{"mailboxes require a session", "POST", "/api/mailboxes", host, "https", "https://" + host, 401},
		{"mailbox changes require same origin", "POST", "/api/mailboxes", host, "https", "https://other.example.test", 403},
		{"private setup", "POST", "/api/setup/identity", host, "https", "https://" + host, 401},
		{"private plugin install", "POST", "/api/plugins/repository", host, "https", "https://" + host, 401},
		{"protected plugin entry points", "GET", "/api/plugin-entrypoints", host, "https", "", 401},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "http://"+test.host+test.path, strings.NewReader("{}"))
			request.Header.Set("X-Forwarded-Proto", test.proto)
			request.Header.Set("Origin", test.origin)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("got %d, want %d", response.Code, test.status)
			}
		})
	}
}

func TestWebmailSessionCookieAndExpiry(t *testing.T) {
	sessions := newWebmailSessions()
	token, err := sessions.create("second@example.test", "fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	setWebmailCookie(response, token, int(sessionLife.Seconds()))
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing session cookie")
	}
	cookie := cookies[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected session cookie options: %#v", cookie)
	}
	request := httptest.NewRequest("GET", "https://mail.example.test", nil)
	request.AddCookie(cookie)
	if session, ok := sessions.find(request); !ok || session.password != "fixture-password" || session.address != "second@example.test" {
		t.Fatal("valid session was not accepted")
	}
	sessions.sessions[token] = webmailSession{expires: time.Now().Add(-time.Second)}
	if _, ok := sessions.find(request); ok {
		t.Fatal("expired session was accepted")
	}
}

func TestWebmailMailboxCreationUsesDomainAdminSession(t *testing.T) {
	const password = "second-test-password"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "setup.json"), []byte(`{"step":4,"domain":"primary.test","address":"hi@primary.test","host":"mail.primary.test","mode":"relay"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "domains.json"), []byte(`{"hosted":[{"domain":"secondary.test","address":"hanz@secondary.test"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	runtime := t.TempDir()
	manager, err := setup.Open(dir, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtime, "config", "postfix-accounts.cf"), []byte("hi@primary.test|{BLF-CRYPT}primary-hash\n"), 0600); err != nil {
		t.Fatal(err)
	}
	sessions := newWebmailSessions()
	handler := webmailAdmin(sessions, manager)

	for _, test := range []struct {
		name, address string
		want          int
	}{
		{"signed out", "", http.StatusUnauthorized},
		{"unrelated mailbox", "other@secondary.test", http.StatusUnprocessableEntity},
		{"domain admin", "hanz@secondary.test", http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/api/mailboxes", strings.NewReader(`{"domain":"secondary.test","mailbox":"support","password":"`+password+`"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.address != "" {
				token, err := sessions.create(test.address, "mailbox-password")
				if err != nil {
					t.Fatal(err)
				}
				request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status %d, want %d: %s", response.Code, test.want, response.Body)
			}
		})
	}
	if _, account, ok := manager.MailAccount("support@secondary.test"); !ok || account != "support@secondary.test" {
		t.Fatal("the domain admin did not create the mailbox")
	}
}

func TestWebmailDomainManagementUsesOwnerSession(t *testing.T) {
	const owner = "hi@example.test"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "setup.json"), []byte(`{"step":4,"domain":"example.test","address":"hi@example.test","host":"mail.example.test","mode":"relay"}`), 0600); err != nil {
		t.Fatal(err)
	}
	manager, err := setup.Open(dir, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	sessions := newWebmailSessions()
	handler := webmailAdmin(sessions, manager)
	for _, test := range []struct {
		name, address string
		want          int
	}{
		{"signed out", "", http.StatusUnauthorized},
		{"secondary", "other@secondary.test", http.StatusForbidden},
		{"owner", owner, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/api/domains/start", strings.NewReader(`{"domain":"secondary.test","mailbox":"other"}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Layzure-Mailbox", owner)
			if test.address != "" {
				token, err := sessions.create(test.address, "mailbox-password")
				if err != nil {
					t.Fatal(err)
				}
				request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status %d, want %d: %s", response.Code, test.want, response.Body)
			}
			draft := manager.Domains().Draft
			if test.address == owner && (draft == nil || draft.Address != "other@secondary.test") {
				t.Fatalf("owner could not start a domain: %+v", draft)
			}
			if test.address != owner && draft != nil {
				t.Fatal("request changed domain setup without owner access")
			}
		})
	}
}
