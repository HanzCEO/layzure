package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HanzCEO/layzure/internal/plugin"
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
