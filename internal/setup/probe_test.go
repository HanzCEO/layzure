package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emersion/go-smtp"
)

func TestProbeOnlyConfirmsCurrentTestRecipient(t *testing.T) {
	dir := t.TempDir()
	recipient := "layzure-check-token@example.com"
	if err := writeFile(dir, "probe", []byte(recipient)); err != nil {
		t.Fatal(err)
	}
	probe := &probeSession{runtime: dir}
	if err := probe.Rcpt("user@example.net", &smtp.RcptOptions{}); err == nil {
		t.Fatal("accepted a general mail recipient before activation")
	}
	if _, err := os.Stat(filepath.Join(dir, "seen")); !os.IsNotExist(err) {
		t.Fatalf("unexpected confirmation file: %v", err)
	}
	if err := probe.Rcpt(recipient, &smtp.RcptOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := probe.Data(strings.NewReader("test message")); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{runtime: dir, state: savedState{Probe: recipient}}
	if !manager.probeSeen() {
		t.Fatal("did not confirm the delivered test")
	}
	manager.state.Probe = "layzure-check-other@example.com"
	if manager.probeSeen() {
		t.Fatal("accepted confirmation from an earlier test")
	}
}

func TestActivationRequiresProofEvenWithDirectAPIUse(t *testing.T) {
	dir := t.TempDir()
	manager := &Manager{runtime: dir, state: savedState{State: State{Step: 3}}}
	if err := manager.Activate(context.Background()); err == nil {
		t.Fatal("activated without receiving a test message")
	}
	if _, err := os.Stat(filepath.Join(dir, "ready")); !os.IsNotExist(err) {
		t.Fatalf("unexpected activation file: %v", err)
	}
}
