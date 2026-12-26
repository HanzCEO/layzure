package setup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func openStatusManager(t *testing.T, step int) *Manager {
	t.Helper()
	dir := t.TempDir()
	runtime := t.TempDir()
	manager, err := Open(dir, runtime, NewCertificates(dir, runtime))
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.save(savedState{State: State{Step: step}}); err != nil {
		t.Fatal(err)
	}
	return manager
}

func TestMailOnlineFollowsMailHealthMarker(t *testing.T) {
	manager := openStatusManager(t, 4)
	if manager.Status().MailOnline {
		t.Fatal("reported mail online before the healthcheck marker existed")
	}
	if err := writeFile(manager.runtime, "health", nil); err != nil {
		t.Fatal(err)
	}
	if !manager.Status().MailOnline {
		t.Fatal("ignored a fresh mail healthcheck marker")
	}
	stale := time.Now().Add(-2 * mailHealthWindow)
	if err := os.Chtimes(filepath.Join(manager.runtime, "health"), stale, stale); err != nil {
		t.Fatal(err)
	}
	if manager.Status().MailOnline {
		t.Fatal("treated a stale healthcheck marker as online")
	}
}

func TestMailOnlineIsOffBeforeActivation(t *testing.T) {
	manager := openStatusManager(t, 3)
	if err := writeFile(manager.runtime, "health", nil); err != nil {
		t.Fatal(err)
	}
	if manager.Status().MailOnline {
		t.Fatal("reported mail online before setup activation")
	}
}
