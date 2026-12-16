package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pluginZIP(t *testing.T, version string, files map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	manifest := `{"api":1,"id":"example","name":"Example","version":` + string(mustJSON(t, version)) +
		`,"browser":"web/main.mjs","server":"server.mjs","requests":["/api/example","/api/core"],"messageAction":"Record message","jobs":[{"id":"daily","schedule":"0 9 * * *"}]}`
	for name, content := range map[string]string{
		"fixture-HEAD/layzure.json": manifest,
		"fixture-HEAD/web/main.mjs": "export function activate() {}",
		"fixture-HEAD/server.mjs": `
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
const data = process.env.LAYZURE_PLUGIN_DATA;
export function beforeRequest(request, host) {
  if (request.path === '/api/example') return { status: 200, headers: { 'Content-Type': ['text/plain'] }, body: host.address };
}
export function afterResponse({ request, response }) {
  if (request.path === '/api/core') return { ...response, body: response.body + ' extended' };
}
export const jobs = { daily: (_, host) => writeFile(join(data, 'daily'), host.address) };
export const onMessage = message => writeFile(join(data, 'message'), message.subject);
`,
	} {
		files[name] = content
	}
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func openStore(t *testing.T, dir string) *Store {
	t.Helper()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestPackageLifecycle(t *testing.T) {
	store := openStore(t, t.TempDir())
	v1 := pluginZIP(t, "1.0", map[string]string{})
	v2 := pluginZIP(t, "2.0", map[string]string{})
	repo := "https://github.com/example/plugin"
	store.fetch = func(_ context.Context, source string) ([]byte, error) {
		if source != repo {
			t.Fatalf("unexpected repository %s", source)
		}
		return v1, nil
	}
	installed, err := store.InstallRepository(t.Context(), repo+".git")
	if err != nil || installed.AutoUpdate || installed.Repository != repo {
		t.Fatalf("unexpected install: %+v, %v", installed, err)
	}
	store.fetch = func(context.Context, string) ([]byte, error) { return v2, nil }
	if changed, err := store.Update(t.Context(), installed.ID, true); err != nil || changed {
		t.Fatalf("manual mode allowed auto-update: %t, %v", changed, err)
	}
	if changed, err := store.Update(t.Context(), installed.ID, false); err != nil || !changed {
		t.Fatalf("manual update failed: %t, %v", changed, err)
	}
	if err := store.Toggle(installed.ID, true); err != nil {
		t.Fatal(err)
	}
	store.fetch = func(context.Context, string) ([]byte, error) { return nil, errors.New("fixture download error") }
	if _, err := store.Update(t.Context(), installed.ID, true); err == nil {
		t.Fatal("expected update error")
	}
	reopened := openStore(t, store.dir)
	current, found := reopened.Get(installed.ID)
	if !found || current.Version != "2.0" || !current.AutoUpdate || current.UpdateError == "" ||
		!current.Scheduled["daily"].NextRun.Equal(installed.Scheduled["daily"].NextRun) {
		t.Fatalf("failed to preserve the active version and job state: %+v", current)
	}
	reopened.fetch = func(context.Context, string) ([]byte, error) { return v2, nil }
	if changed, err := reopened.Update(t.Context(), installed.ID, true); err != nil || changed {
		t.Fatalf("unchanged source: %t, %v", changed, err)
	}
	current, _ = reopened.Get(installed.ID)
	if current.UpdateError != "" {
		t.Fatal("successful update check did not clear the previous error")
	}
	reopened.fetch = func(context.Context, string) ([]byte, error) { return v1, nil }
	if changed, err := reopened.Update(t.Context(), installed.ID, true); err != nil || !changed {
		t.Fatalf("automatic update failed: %t, %v", changed, err)
	}
}

func TestZIPReplacementAndTraversal(t *testing.T) {
	store := openStore(t, t.TempDir())
	unsafe := pluginZIP(t, "1", map[string]string{"fixture-HEAD/../../write-outside": "unsafe"})
	if _, err := store.InstallZIP(unsafe, ""); err == nil {
		t.Fatal("archive with an escaping path was accepted")
	}
	original := pluginZIP(t, "1", map[string]string{})
	entry, err := store.InstallZIP(original, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Toggle(entry.ID, true); err == nil {
		t.Fatal("enabled automatic updates without a repository")
	}
	if _, err := store.InstallZIP(original, "other-plugin"); err == nil {
		t.Fatal("replaced a mismatched plugin ID")
	}
	updated, err := store.InstallZIP(pluginZIP(t, "2", map[string]string{}), entry.ID)
	if err != nil || updated.Version != "2" || updated.AutoUpdate {
		t.Fatalf("ZIP replacement: %+v, %v", updated, err)
	}
	if err := store.Remove(entry.ID); err != nil {
		t.Fatal(err)
	}
	if len(openStore(t, store.dir).List()) != 0 {
		t.Fatal("plugin survived removal and restart")
	}
}

func TestPluginRuntime(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node.js is not installed")
	}
	store := openStore(t, t.TempDir())
	entry, err := store.InstallZIP(pluginZIP(t, "1", map[string]string{}), "")
	if err != nil {
		t.Fatal(err)
	}
	host := HostContext{Address: "owner@example.test"}
	handler := store.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("core"))
	}), func(*http.Request) HostContext { return host })
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/example", http.StatusOK, host.Address},
		{"/api/core", http.StatusAccepted, "core extended"},
		{"/api/core-other", http.StatusAccepted, "core"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if response.Code != tc.status || response.Body.String() != tc.body {
			t.Fatalf("%s returned %d: %s", tc.path, response.Code, response.Body.String())
		}
	}
	assets := http.NewServeMux()
	assets.HandleFunc("GET /api/plugin-assets/{id}/{digest}/{file...}", store.ServeAsset)
	response := httptest.NewRecorder()
	assets.ServeHTTP(response, httptest.NewRequest(http.MethodGet, store.BrowserEntries()[0], nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "activate()") ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("plugin asset returned %d: %s, %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	if err := store.MailAction(t.Context(), entry.ID, entry.Digest, host, map[string]string{"subject": "Test message"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store.dir, "data", entry.ID, "message"))
	if err != nil || string(data) != "Test message" {
		t.Fatalf("message action: %s, %v", data, err)
	}

	due := entry.Scheduled["daily"].NextRun
	store.runDue(t.Context(), host, due)
	deadline := time.Now().Add(5 * time.Second)
	for {
		current, _ := store.Get(entry.ID)
		status := current.Scheduled["daily"]
		if status.Result == "Succeeded" {
			if status.LastRun == nil || !status.LastRun.Equal(due) || !status.NextRun.Equal(due.AddDate(0, 0, 1)) {
				t.Fatalf("unexpected job state: %+v", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish: %+v", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, err = os.ReadFile(filepath.Join(store.dir, "data", entry.ID, "daily"))
	if err != nil || string(data) != host.Address {
		t.Fatalf("scheduled job: %s, %v", data, err)
	}
}
