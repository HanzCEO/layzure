package setup

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectDKIMKeySurvivesReopeningSetup(t *testing.T) {
	dir := t.TempDir()
	runtime := t.TempDir()
	manager, err := Open(dir, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.save(savedState{State: State{Step: 2, Domain: "example.test"}}); err != nil {
		t.Fatal(err)
	}
	if err := manager.PrepareDirect(); err != nil {
		t.Fatal(err)
	}
	record := manager.Status().DKIMRecord
	if !strings.HasPrefix(record, "v=DKIM1; k=rsa; p=MIIB") {
		t.Fatalf("expected a 2048-bit public DKIM value, got %q", record)
	}
	manager, err = Open(dir, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.PrepareDirect(); err != nil {
		t.Fatal(err)
	}
	if manager.Status().DKIMRecord != record {
		t.Fatal("regenerated a key that may already be in DNS")
	}
	if err := manager.stageSigningKey(manager.Status()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(runtime, "config", "layzure-dkim.private"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("signing key permissions = %s", info.Mode().Perm())
	}
}

func TestSPFRequiresAnIPv4AuthorizationBeforeAll(t *testing.T) {
	ip := netip.MustParseAddr("192.0.2.10")
	for record, expected := range map[string]bool{
		"v=spf1 ip4:192.0.2.10 -all":    true,
		"v=spf1 +ip4:192.0.2.0/24 ~all": true,
		"v=spf1 -ip4:192.0.2.0/24 +all": false,
		"v=spf1 -all ip4:192.0.2.10":    false,
		"v=spf1 ip4:192.0.2.11 -all":    false,
		"unrelated txt ip4:192.0.2.10":  false,
	} {
		if result := spfAuthorizesAddress(record, ip); result != expected {
			t.Errorf("%s returned %t, want %t", record, result, expected)
		}
	}
}
