package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/HanzCEO/layzure/internal/mailbox"
)

func TestImportedPluginDispatchAndRemoval(t *testing.T) {
	requests := make(chan string, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Message mailbox.Message
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&payload) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		requests <- payload.Message.Text
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()

	store := Store{Mounted: t.TempDir(), Imported: filepath.Join(t.TempDir(), "imports")}
	manifest := Manifest{Version: 1, ID: "notes", Name: "Notes", Endpoint: receiver.URL}
	if err := store.Install(manifest); err != nil {
		t.Fatal(err)
	}
	if err := store.Install(manifest); err == nil {
		t.Fatal("overwrote an installed plugin")
	}
	catalog, err := store.List()
	if err != nil || len(catalog.Available) != 1 || !catalog.Available[0].Imported {
		t.Fatalf("missing imported plugin: %#v %v", catalog, err)
	}

	message := mailbox.Message{Text: "Only the selected message"}
	if err := store.Send(context.Background(), manifest.ID, receiver.URL+"/different", message); err == nil {
		t.Fatal("accepted an endpoint other than the one confirmed by the user")
	}
	if err := store.Send(context.Background(), manifest.ID, receiver.URL, message); err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-requests:
		if body != message.Text {
			t.Fatalf("got %q, want %q", body, message.Text)
		}
	default:
		t.Fatal("no webhook request received")
	}
	if err := store.Remove(manifest.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Send(context.Background(), manifest.ID, receiver.URL, message); err == nil {
		t.Fatal("removal left the plugin enabled")
	}
}

func TestServerManagedPluginCannotBeReplacedOrRemoved(t *testing.T) {
	store := Store{Mounted: t.TempDir(), Imported: t.TempDir()}
	manifest := Manifest{Version: 1, ID: "notes", Name: "Notes", Endpoint: "https://example.test/hooks"}
	payload, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Mounted, "notes.json"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.Install(manifest); err == nil {
		t.Fatal("replaced a server-managed plugin")
	}
	if err := store.Remove(manifest.ID); err == nil {
		t.Fatal("removed a server-managed plugin")
	}
	catalog, err := store.List()
	if err != nil || len(catalog.Available) != 1 || catalog.Available[0].Imported {
		t.Fatalf("missing server-managed plugin: %#v %v", catalog, err)
	}
}
