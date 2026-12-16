package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HanzCEO/layzure/internal/setup"
)

func TestAgentSettingsPersistence(t *testing.T) {
	dir, runtime := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "setup.json")
	if err := os.WriteFile(path, []byte(`{"step":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	open := func() *setup.Manager {
		t.Helper()
		manager, err := setup.Open(dir, runtime, nil)
		if err != nil {
			t.Fatal(err)
		}
		return manager
	}
	settings := func(manager *setup.Manager, method, body string, status int) agentSettingsView {
		t.Helper()
		mux := http.NewServeMux()
		registerAgentSettings(mux, manager)
		request := httptest.NewRequest(method, "/api/assistant/settings", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("status %d, want %d: %s", response.Code, status, response.Body)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil {
			t.Fatal(err)
		}
		if _, containsKey := fields["apiKey"]; containsKey || strings.Contains(response.Body.String(), "test-secret") {
			t.Fatal("response exposes the API key")
		}
		var view agentSettingsView
		if err := json.Unmarshal(response.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		return view
	}

	manager := open()
	if got := settings(manager, http.MethodGet, "", http.StatusOK); got != (agentSettingsView{}) {
		t.Fatalf("unexpected default settings: %+v", got)
	}
	want := agentSettingsView{BaseURL: "https://model.example/v1", Model: "example-model", HasAPIKey: true}
	if got := settings(manager, http.MethodPost, `{"baseURL":"https://model.example/v1","model":"example-model","apiKey":"test-secret"}`, http.StatusOK); got != want {
		t.Fatalf("saved settings = %+v, want %+v", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("settings file permissions = %o, want 0600", info.Mode().Perm())
	}

	manager = open()
	if got := settings(manager, http.MethodGet, "", http.StatusOK); got != want {
		t.Fatalf("reopened settings = %+v, want %+v", got, want)
	}
	settings(manager, http.MethodPost, `{"baseURL":"file:///v1","model":"example-model"}`, http.StatusUnprocessableEntity)
	want.Model = "another-model"
	if got := settings(manager, http.MethodPost, `{"baseURL":"https://model.example/v1","model":"another-model"}`, http.StatusOK); got != want {
		t.Fatalf("updated model settings = %+v, want %+v", got, want)
	}
	config, err := manager.AgentConfig()
	if err != nil || config.APIKey != "test-secret" {
		t.Fatal("saved key unavailable to the server after reopening and editing the model")
	}
	want.BaseURL, want.HasAPIKey = "https://other.example/v1", false
	if got := settings(manager, http.MethodPost, `{"baseURL":"https://other.example/v1","model":"another-model"}`, http.StatusOK); got != want {
		t.Fatalf("updated server settings = %+v, want %+v", got, want)
	}
	settings(manager, http.MethodPost, `{"baseURL":"https://other.example/v1","model":"another-model","apiKey":"test-secret"}`, http.StatusOK)
	if got := settings(manager, http.MethodPost, `{"baseURL":"https://other.example/v1","model":"another-model","apiKey":""}`, http.StatusOK); got != want {
		t.Fatalf("removed key settings = %+v, want %+v", got, want)
	}
}
